// Package scanner executes one disk scan and streams protocol events.
//
// A scan has three phases:
//
//  1. Planning: rules are expanded into candidates, for example one candidate
//     per folder in ~/Library/Caches or one per browser profile.
//  2. Measuring: every candidate is a set of directory trees measured by the
//     walker worker pool. A candidate is emitted as soon as all its trees are
//     measured, so the app can show findings while the scan is still running.
//  3. Large files: the user folders are walked for big files and packages;
//     the biggest ones are emitted at the end because they need sorting.
//
// The scanner never modifies the filesystem. All I/O is read-only.
package scanner

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
	"github.com/zverobot1k/sleepyCleaner/core/internal/rules"
	"github.com/zverobot1k/sleepyCleaner/core/internal/walker"
)

// Defaults for Config fields left zero.
const (
	DefaultLargeFileThreshold = 250 << 20 // 250 MB on disk
	DefaultMaxLargeFiles      = 50
	DefaultProgressInterval   = 100 * time.Millisecond
	// maxInaccessibleReported caps the list in the summary; the full number
	// is kept in InaccessibleCount.
	maxInaccessibleReported = 20
)

// Config controls one scan.
type Config struct {
	// ScanID is copied into every emitted event.
	ScanID string
	// Home is the user's home directory. Empty means os.UserHomeDir().
	Home string
	// RunningApps is the bundle identifiers of apps running right now.
	// Caches of these apps are reported as "review" with note app_running.
	RunningApps []string
	// Workers is the number of directory walker goroutines. Zero picks a
	// default based on the CPU count.
	Workers int
	// LargeFileThreshold is the minimum allocated size of a large file.
	LargeFileThreshold int64
	// MaxLargeFiles is how many large files are reported.
	MaxLargeFiles int
	// ProgressInterval is how often a progress event is emitted while
	// scanning. Zero means DefaultProgressInterval.
	ProgressInterval time.Duration
}

func (c Config) withDefaults() Config {
	if c.Workers < 1 {
		workers := runtime.NumCPU() - 1
		if workers < 2 {
			workers = 2
		}
		if workers > 4 {
			workers = 4
		}
		c.Workers = workers
	}
	if c.LargeFileThreshold <= 0 {
		c.LargeFileThreshold = DefaultLargeFileThreshold
	}
	if c.MaxLargeFiles <= 0 {
		c.MaxLargeFiles = DefaultMaxLargeFiles
	}
	if c.ProgressInterval <= 0 {
		c.ProgressInterval = DefaultProgressInterval
	}
	return c
}

// Emitter receives events in order. The scanner calls it from one goroutine
// at a time. Returning an error aborts the scan.
type Emitter func(protocol.Event) error

// candidate is one finding being measured. It is emitted once every target
// tree has reported its totals.
type candidate struct {
	item protocol.Item
	// targets are the directory trees that make up the finding. Most
	// candidates have one target; a browser profile combines several cache
	// folders into one finding.
	targets   []string
	remaining int

	bytes    int64
	files    int64
	modified int64
}

type hardLinkKey struct {
	dev    uint32
	fileID uint64
}

type largeFile struct {
	path     string
	name     string
	bytes    int64
	files    int64
	modified int64
	risk     protocol.Risk
}

type scan struct {
	cfg    Config
	ctx    context.Context
	cancel context.CancelFunc
	emit   Emitter
	pool   *walker.Pool
	home   string

	started time.Time
	running map[string]struct{}

	// mu serializes event emission and guards the fields below.
	mu                sync.Mutex
	writeErr          error
	itemsFound        int
	bytesSafe         int64
	bytesReview       int64
	bytesDanger       int64
	inaccessible      []protocol.Inaccessible
	inaccessibleCount int
	inaccessibleSeen  map[string]struct{}
	largeFilesOmitted int

	// filesScanned counts entries reported by walker.OnFile across all
	// trees; workers update it without taking mu.
	filesScanned atomic.Int64

	progressStop chan struct{}
	progressWG   sync.WaitGroup

	largeMu         sync.Mutex
	largeCandidates []largeFile

	seenMu sync.Mutex
	seen   map[hardLinkKey]struct{}
}

// Run performs one scan, streaming started, item, progress and done events
// through emit, and returns the summary that was sent in the done event.
//
// Cancelling ctx stops the scan at the next directory entry: Run still emits
// a done event, with Summary.Cancelled set, and returns normally. An error is
// returned only when emit fails or the home directory cannot be determined.
func Run(ctx context.Context, cfg Config, emit Emitter) (protocol.Summary, error) {
	cfg = cfg.withDefaults()

	s := &scan{
		cfg:              cfg,
		emit:             emit,
		started:          time.Now(),
		running:          make(map[string]struct{}, len(cfg.RunningApps)),
		inaccessibleSeen: make(map[string]struct{}),
		seen:             make(map[hardLinkKey]struct{}),
	}
	if s.cfg.Home == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return protocol.Summary{}, err
		}
		s.cfg.Home = home
	}
	s.home = s.cfg.Home
	for _, bundleID := range cfg.RunningApps {
		s.running[bundleID] = struct{}{}
	}

	scanCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	s.ctx = scanCtx
	s.cancel = cancel

	if err := s.send(protocol.Event{Ev: protocol.EvStarted}); err != nil {
		return protocol.Summary{}, err
	}

	s.pool = walker.NewPool(scanCtx, cfg.Workers)
	defer s.pool.Close()

	s.startProgress()
	s.plan()
	s.startLargeFiles()

	s.pool.Wait()
	s.stopProgress()
	s.emitLargeFiles()

	if err := s.writeError(); err != nil {
		return protocol.Summary{}, err
	}

	summary := s.summary(scanCtx.Err() != nil)
	if err := s.send(protocol.Event{Ev: protocol.EvDone, Summary: &summary}); err != nil {
		return summary, err
	}
	return summary, nil
}

// homePath joins parts under the home directory.
func (s *scan) homePath(parts ...string) string {
	return filepath.Join(append([]string{s.home}, parts...)...)
}

// send emits an event with the protocol version and scan ID filled in.
func (s *scan) send(event protocol.Event) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.sendLocked(event)
}

// sendLocked is send for callers that already hold s.mu. A write failure
// cancels the scan so workers stop promptly.
func (s *scan) sendLocked(event protocol.Event) error {
	if s.writeErr != nil {
		return s.writeErr
	}
	event.Version = protocol.Version
	event.ScanID = s.cfg.ScanID
	if err := s.emit(event); err != nil {
		s.writeErr = err
		s.cancel()
		return err
	}
	return nil
}

func (s *scan) writeError() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.writeErr
}

// plan turns the rules into candidates and starts measuring them.
func (s *scan) plan() {
	for _, rule := range rules.FixedRules() {
		path := s.homePath(rule.RelPath...)
		s.measure(&candidate{
			item: protocol.Item{
				ID:       rule.ID,
				RuleID:   rule.ID,
				Group:    rule.Group,
				Name:     rule.Name,
				Path:     path,
				Risk:     rule.Risk,
				BundleID: rule.BundleID,
			},
			targets: []string{path},
		})
	}
	s.planAppCaches()
	s.planUserLogs()
	s.planBrowsers()
}

// planAppCaches creates one candidate per folder in ~/Library/Caches. The
// folder name is the bundle identifier of the app that owns the cache.
func (s *scan) planAppCaches() {
	base := s.homePath("Library", "Caches")
	entries, err := readChildren(base)
	if err != nil {
		s.noteListingError(rules.AppCaches, base, err)
		return
	}
	for _, entry := range entries {
		if !isVisible(entry.Name) || entry.Kind != walker.KindDir {
			continue
		}
		path := filepath.Join(base, entry.Name)
		s.measure(&candidate{
			item: protocol.Item{
				ID:       rules.AppCaches + ":" + entry.Name,
				RuleID:   rules.AppCaches,
				Group:    protocol.GroupCaches,
				Name:     entry.Name,
				Path:     path,
				Risk:     protocol.RiskSafe,
				BundleID: entry.Name,
			},
			targets: []string{path},
		})
	}
}

// planUserLogs creates one candidate per entry in ~/Library/Logs.
func (s *scan) planUserLogs() {
	base := s.homePath("Library", "Logs")
	entries, err := readChildren(base)
	if err != nil {
		s.noteListingError(rules.UserLogs, base, err)
		return
	}
	for _, entry := range entries {
		if !isVisible(entry.Name) || (entry.Kind != walker.KindDir && entry.Kind != walker.KindFile) {
			continue
		}
		path := filepath.Join(base, entry.Name)
		s.measure(&candidate{
			item: protocol.Item{
				ID:     rules.UserLogs + ":" + entry.Name,
				RuleID: rules.UserLogs,
				Group:  protocol.GroupLogs,
				Name:   entry.Name,
				Path:   path,
				Risk:   protocol.RiskSafe,
			},
			targets: []string{path},
		})
	}
}

// planBrowsers creates one candidate per browser profile that has any cache
// folders. Only the cache folders are measured, never the whole profile.
func (s *scan) planBrowsers() {
	cacheDirs := rules.BrowserCacheDirs()
	for _, browser := range rules.Browsers() {
		supportParts := append([]string{"Library", "Application Support"}, browser.SupportDir...)
		supportDir := s.homePath(supportParts...)
		profiles, err := readChildren(supportDir)
		if err != nil {
			s.noteListingError(rules.BrowserCache, supportDir, err)
			continue
		}
		for _, entry := range profiles {
			if !isVisible(entry.Name) || entry.Kind != walker.KindDir {
				continue
			}
			profilePath := filepath.Join(supportDir, entry.Name)
			// Targets are existing cache folders; a profile that never
			// opened a page usually has none.
			var targets []string
			for _, cacheDir := range cacheDirs {
				path := filepath.Join(append([]string{profilePath}, cacheDir...)...)
				if _, err := os.Lstat(path); err == nil {
					targets = append(targets, path)
				}
			}
			if len(targets) == 0 {
				continue
			}
			s.measure(&candidate{
				item: protocol.Item{
					ID:       rules.BrowserCache + ":" + browser.BundleID + ":" + entry.Name,
					RuleID:   rules.BrowserCache,
					Group:    protocol.GroupBrowsers,
					Name:     entry.Name,
					Path:     profilePath,
					Risk:     protocol.RiskSafe,
					BundleID: browser.BundleID,
				},
				targets: targets,
			})
		}
	}
}

// measure starts the walker trees for c. The candidate is emitted by
// finishTarget when its last tree completes.
func (s *scan) measure(c *candidate) {
	// A cache that belongs to a running app may be recreated right away or
	// disrupt the app, so it is no longer a safe deletion.
	if c.item.BundleID != "" {
		if _, running := s.running[c.item.BundleID]; running {
			c.item.Risk = protocol.RiskReview
			c.item.Note = rules.NoteAppRunning
		}
	}
	c.remaining = len(c.targets)
	for _, targetPath := range c.targets {
		tree := &walker.Tree{
			Path:   targetPath,
			Seen:   s.seenFile,
			OnFile: func(string, walker.Entry) { s.filesScanned.Add(1) },
		}
		tree.OnDone = func(_ *walker.Tree, totals walker.Totals) {
			s.finishTarget(c, targetPath, totals)
		}
		s.pool.Measure(tree)
	}
}

// finishTarget folds one tree's totals into its candidate and emits the
// candidate once every tree is done. It runs on walker worker goroutines.
func (s *scan) finishTarget(c *candidate, targetPath string, totals walker.Totals) {
	if s.ctx.Err() != nil {
		return // cancelled: do not start reporting new findings
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	c.remaining--
	switch {
	case totals.Err != nil:
		// The root of this tree is missing or unreadable. Missing optional
		// locations are normal (many caches simply do not exist); a denied
		// location is worth telling the user about.
		if errors.Is(totals.Err, fs.ErrPermission) {
			s.recordInaccessibleLocked(c.item.RuleID, targetPath)
		}
	default:
		c.bytes += totals.Bytes
		c.files += totals.Files
		if totals.Modified > c.modified {
			c.modified = totals.Modified
		}
		if totals.Denied {
			// Some inner folders were unreadable: the totals are partial.
			s.recordInaccessibleLocked(c.item.RuleID, targetPath)
		}
	}

	if c.remaining > 0 || c.bytes <= 0 {
		return
	}
	item := c.item
	item.Bytes = c.bytes
	item.Files = c.files
	item.ModifiedUnix = c.modified
	s.emitItemLocked(item)
}

// startLargeFiles walks the user folders and measures packages as single
// items.
func (s *scan) startLargeFiles() {
	for _, rel := range rules.LargeFileDirs() {
		dir := s.homePath(rel...)
		info, err := os.Lstat(dir)
		if err != nil {
			s.noteListingError(rules.LargeFile, dir, err)
			continue
		}
		if !info.IsDir() {
			continue
		}
		tree := &walker.Tree{
			Path:         dir,
			SkipHidden:   true,
			SkipPackages: true,
			Seen:         s.seenFile,
			OnFile: func(parent string, entry walker.Entry) {
				s.filesScanned.Add(1)
				if entry.Alloc < s.cfg.LargeFileThreshold {
					return
				}
				s.addLargeCandidate(largeFile{
					path:     filepath.Join(parent, entry.Name),
					name:     entry.Name,
					bytes:    entry.Alloc,
					files:    1,
					modified: entry.ModTime,
					risk:     rules.LargeFileRisk(entry.Name),
				})
			},
			OnPackage: s.measurePackage,
		}
		rootPath := dir
		tree.OnDone = func(_ *walker.Tree, totals walker.Totals) {
			if errors.Is(totals.Err, fs.ErrPermission) || totals.Denied {
				s.mu.Lock()
				s.recordInaccessibleLocked(rules.LargeFile, rootPath)
				s.mu.Unlock()
			}
		}
		s.pool.Measure(tree)
	}
}

// measurePackage measures a package bundle (an .app, a photo library, a
// virtual machine) as one item, so its internals are never listed
// individually.
func (s *scan) measurePackage(path string) {
	name := filepath.Base(path)
	tree := &walker.Tree{
		Path:   path,
		Seen:   s.seenFile,
		OnFile: func(string, walker.Entry) { s.filesScanned.Add(1) },
	}
	tree.OnDone = func(_ *walker.Tree, totals walker.Totals) {
		if totals.Err != nil || totals.Bytes < s.cfg.LargeFileThreshold {
			return
		}
		s.addLargeCandidate(largeFile{
			path:     path,
			name:     name,
			bytes:    totals.Bytes,
			files:    totals.Files,
			modified: totals.Modified,
			risk:     rules.LargeFileRisk(name),
		})
	}
	s.pool.Measure(tree)
}

func (s *scan) addLargeCandidate(file largeFile) {
	s.largeMu.Lock()
	s.largeCandidates = append(s.largeCandidates, file)
	s.largeMu.Unlock()
}

// emitLargeFiles sorts the large file candidates and emits the biggest ones.
func (s *scan) emitLargeFiles() {
	if s.ctx.Err() != nil {
		return
	}
	s.largeMu.Lock()
	candidates := append([]largeFile(nil), s.largeCandidates...)
	s.largeMu.Unlock()

	sort.Slice(candidates, func(i, j int) bool {
		if candidates[i].bytes != candidates[j].bytes {
			return candidates[i].bytes > candidates[j].bytes
		}
		return candidates[i].path < candidates[j].path
	})
	omitted := 0
	if len(candidates) > s.cfg.MaxLargeFiles {
		omitted = len(candidates) - s.cfg.MaxLargeFiles
		candidates = candidates[:s.cfg.MaxLargeFiles]
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.largeFilesOmitted = omitted
	for _, file := range candidates {
		s.emitItemLocked(protocol.Item{
			ID:           rules.LargeFile + ":" + file.path,
			RuleID:       rules.LargeFile,
			Group:        protocol.GroupLargeFiles,
			Name:         file.name,
			Path:         file.path,
			Bytes:        file.bytes,
			Files:        file.files,
			Risk:         file.risk,
			ModifiedUnix: file.modified,
		})
	}
}

// emitItemLocked records and sends one finding. Caller must hold s.mu.
func (s *scan) emitItemLocked(item protocol.Item) {
	s.itemsFound++
	switch item.Risk {
	case protocol.RiskSafe:
		s.bytesSafe += item.Bytes
	case protocol.RiskReview:
		s.bytesReview += item.Bytes
	case protocol.RiskDangerous:
		s.bytesDanger += item.Bytes
	}
	_ = s.sendLocked(protocol.Event{Ev: protocol.EvItem, Item: &item})
}

// recordInaccessibleLocked remembers a protected location. The list is
// capped; the count keeps growing. Caller must hold s.mu.
func (s *scan) recordInaccessibleLocked(ruleID, path string) {
	key := ruleID + "|" + path
	if _, duplicate := s.inaccessibleSeen[key]; duplicate {
		return
	}
	s.inaccessibleSeen[key] = struct{}{}
	s.inaccessibleCount++
	if len(s.inaccessible) < maxInaccessibleReported {
		s.inaccessible = append(s.inaccessible, protocol.Inaccessible{RuleID: ruleID, Path: path})
	}
}

// noteListingError records a directory that could not be listed while
// planning. Missing directories are normal and ignored; anything else is
// logged to the summary when it is a permission problem.
func (s *scan) noteListingError(ruleID, path string, err error) {
	if !errors.Is(err, fs.ErrPermission) {
		return
	}
	s.mu.Lock()
	s.recordInaccessibleLocked(ruleID, path)
	s.mu.Unlock()
}

// seenFile deduplicates hard-linked files across all measured trees so shared
// blocks are counted once.
func (s *scan) seenFile(dev uint32, fileID uint64) bool {
	s.seenMu.Lock()
	defer s.seenMu.Unlock()
	key := hardLinkKey{dev: dev, fileID: fileID}
	if _, ok := s.seen[key]; ok {
		return true
	}
	s.seen[key] = struct{}{}
	return false
}

// startProgress emits a progress snapshot at a throttled interval.
func (s *scan) startProgress() {
	s.progressStop = make(chan struct{})
	s.progressWG.Add(1)
	go func() {
		defer s.progressWG.Done()
		ticker := time.NewTicker(s.cfg.ProgressInterval)
		defer ticker.Stop()
		for {
			select {
			case <-s.progressStop:
				return
			case <-s.ctx.Done():
				return
			case <-ticker.C:
				s.mu.Lock()
				progress := s.progressLocked()
				err := s.sendLocked(protocol.Event{Ev: protocol.EvProgress, Progress: &progress})
				s.mu.Unlock()
				if err != nil {
					return
				}
			}
		}
	}()
}

func (s *scan) stopProgress() {
	if s.progressStop == nil {
		return
	}
	close(s.progressStop)
	s.progressWG.Wait()
}

// progressLocked snapshots the current counters. Caller must hold s.mu.
func (s *scan) progressLocked() protocol.Progress {
	return protocol.Progress{
		Files:       s.filesScanned.Load(),
		Items:       s.itemsFound,
		BytesSafe:   s.bytesSafe,
		BytesReview: s.bytesReview,
		BytesDanger: s.bytesDanger,
	}
}

// summary builds the final summary.
func (s *scan) summary(cancelled bool) protocol.Summary {
	s.mu.Lock()
	defer s.mu.Unlock()
	summary := protocol.Summary{
		DurationMS:        time.Since(s.started).Milliseconds(),
		FilesScanned:      s.filesScanned.Load(),
		ItemsFound:        s.itemsFound,
		BytesSafe:         s.bytesSafe,
		BytesReview:       s.bytesReview,
		BytesDangerous:    s.bytesDanger,
		Cancelled:         cancelled,
		InaccessibleCount: s.inaccessibleCount,
		LargeFilesOmitted: s.largeFilesOmitted,
	}
	if len(s.inaccessible) > 0 {
		summary.Inaccessible = append([]protocol.Inaccessible(nil), s.inaccessible...)
	}
	return summary
}

// readChildren lists the direct entries of dir.
func readChildren(dir string) ([]walker.Entry, error) {
	var entries []walker.Entry
	err := walker.ReadDir(dir, func(entry walker.Entry) bool {
		entries = append(entries, entry)
		return true
	})
	return entries, err
}

// isVisible reports whether a name does not start with a dot.
func isVisible(name string) bool {
	return name != "" && !strings.HasPrefix(name, ".")
}
