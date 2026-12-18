package walker

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
)

// Totals is an immutable snapshot of a measured tree.
type Totals struct {
	// Bytes is the sum of allocated sizes of all counted entries.
	Bytes int64
	// Files is the number of non-directory entries.
	Files int64
	// Modified is the newest modification time, Unix seconds.
	Modified int64
	// Errors counts directories or entries that could not be read.
	Errors int64
	// Denied is true when at least one location refused access.
	Denied bool
	// Err is set when the root itself could not be measured, for example
	// because it does not exist or permission was denied.
	Err error
}

// Tree describes one thing to measure: a single file or a directory tree.
//
// A Tree is filled by a Pool and must not be copied after Measure is called.
// All callbacks run on worker goroutines.
type Tree struct {
	// Path is the file or directory to measure.
	Path string
	// SkipHidden ignores entries whose names start with a dot. The root
	// itself is always visited.
	SkipHidden bool
	// SkipPackages treats package bundles (.app, .photoslibrary, ...) as
	// leaves: they are reported through OnPackage and not walked.
	SkipPackages bool
	// OnFile, when set, is called for every counted non-directory entry.
	OnFile func(dir string, entry Entry)
	// OnPackage, when set, is called for every skipped package directory.
	OnPackage func(path string)
	// OnDone is called exactly once when the tree has been measured. It may
	// be called synchronously by Measure, before Measure returns.
	OnDone func(tree *Tree, totals Totals)
	// Seen, when set, is asked about regular files with several hard links.
	// Returning true means the file was already counted by another tree and
	// must be skipped, so shared blocks are not counted twice.
	Seen func(dev uint32, fileID uint64) bool

	bytes    atomic.Int64
	files    atomic.Int64
	modified atomic.Int64
	errs     atomic.Int64
	denied   atomic.Bool
	rootErr  error // written once before the tree completes

	// The fields below are guarded by Pool.mu.
	pending int
	visited map[dirKey]struct{}
}

type dirKey struct {
	dev    uint32
	fileID uint64
}

// addEntry adds a non-directory entry to the totals. It reports false when
// the entry was skipped because the same hard-linked file was already counted.
func (t *Tree) addEntry(entry Entry) bool {
	if entry.Kind == KindFile && entry.NLink > 1 && t.Seen != nil && t.Seen(entry.Dev, entry.FileID) {
		return false
	}
	t.files.Add(1)
	t.bytes.Add(entry.Alloc)
	t.raiseModified(entry.ModTime)
	return true
}

// raiseModified stores mod if it is newer than the current value.
func (t *Tree) raiseModified(mod int64) {
	for {
		current := t.modified.Load()
		if mod <= current {
			return
		}
		if t.modified.CompareAndSwap(current, mod) {
			return
		}
	}
}

func (t *Tree) totals() Totals {
	return Totals{
		Bytes:    t.bytes.Load(),
		Files:    t.files.Load(),
		Modified: t.modified.Load(),
		Errors:   t.errs.Load(),
		Denied:   t.denied.Load(),
		Err:      t.rootErr,
	}
}

// complete invokes the tree's OnDone callback with a snapshot of its totals.
func (t *Tree) complete() {
	if t.OnDone != nil {
		t.OnDone(t, t.totals())
	}
}

// job is one directory to enumerate on behalf of a tree.
type job struct {
	tree *Tree
	dir  string
	dev  uint32 // device of the tree root; entries on other devices are skipped
}

// Pool measures trees concurrently with a fixed number of workers.
// Create it with NewPool and release it with Close.
type Pool struct {
	ctx context.Context

	mu     sync.Mutex
	cond   *sync.Cond
	queue  []*job
	active int // queued plus in-progress jobs
	closed bool

	workers sync.WaitGroup
}

// NewPool starts workers goroutines that walk trees until the pool is closed.
// When ctx is cancelled, queued directories are dropped and in-progress ones
// stop at the next entry, so Wait returns quickly with partial totals.
func NewPool(ctx context.Context, workers int) *Pool {
	if workers < 1 {
		workers = 1
	}
	pool := &Pool{ctx: ctx}
	pool.cond = sync.NewCond(&pool.mu)
	pool.workers.Add(workers)
	for i := 0; i < workers; i++ {
		go pool.work()
	}
	return pool
}

// Close stops the workers. Call Wait first so every tree completes.
func (p *Pool) Close() {
	p.mu.Lock()
	p.closed = true
	p.cond.Broadcast()
	p.mu.Unlock()
	p.workers.Wait()
}

// Wait blocks until every queued job has been processed and every OnDone
// callback has returned.
func (p *Pool) Wait() {
	p.mu.Lock()
	for p.active > 0 {
		p.cond.Wait()
	}
	p.mu.Unlock()
}

// Measure starts measuring tree and returns immediately. OnDone is called once
// the tree is complete; for a single file or an unreadable root it is called
// before Measure returns.
func (p *Pool) Measure(tree *Tree) {
	info, err := os.Lstat(tree.Path)
	if err != nil {
		tree.errs.Add(1)
		tree.rootErr = err
		if errors.Is(err, fs.ErrPermission) {
			tree.denied.Store(true)
		}
		tree.complete()
		return
	}
	if !info.IsDir() {
		// A file or a symlink: count it as one entry and never follow it.
		tree.addEntry(entryFromInfo(filepath.Base(tree.Path), info))
		tree.complete()
		return
	}

	var dev uint32
	var fileID uint64
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		dev = uint32(stat.Dev)
		fileID = stat.Ino
	}
	tree.pending = 1
	tree.visited = map[dirKey]struct{}{{dev: dev, fileID: fileID}: {}}

	p.mu.Lock()
	p.active++
	p.queue = append(p.queue, &job{tree: tree, dir: tree.Path, dev: dev})
	p.cond.Signal()
	p.mu.Unlock()
}

func (p *Pool) work() {
	defer p.workers.Done()
	for {
		p.mu.Lock()
		for len(p.queue) == 0 && !p.closed {
			p.cond.Wait()
		}
		if len(p.queue) == 0 {
			p.mu.Unlock()
			return
		}
		next := p.queue[len(p.queue)-1]
		p.queue = p.queue[:len(p.queue)-1]
		p.mu.Unlock()

		p.process(next)

		p.mu.Lock()
		next.tree.pending--
		finished := next.tree.pending == 0
		p.mu.Unlock()

		if finished {
			// Callbacks run without the pool lock because they may start
			// new measurements on the same pool.
			next.tree.complete()
		}

		p.mu.Lock()
		p.active--
		if p.active == 0 {
			p.cond.Broadcast()
		}
		p.mu.Unlock()
	}
}

// process enumerates one directory of a tree and queues its subdirectories.
func (p *Pool) process(next *job) {
	if p.ctx.Err() != nil {
		return // cancelled: drop the job, its tree still completes below
	}
	tree := next.tree
	err := ReadDir(next.dir, func(entry Entry) bool {
		if p.ctx.Err() != nil {
			return false
		}
		hidden := strings.HasPrefix(entry.Name, ".")
		if entry.Kind != KindDir {
			if tree.SkipHidden && hidden {
				return true
			}
			if tree.addEntry(entry) && tree.OnFile != nil {
				tree.OnFile(next.dir, entry)
			}
			return true
		}

		if tree.SkipHidden && hidden {
			return true
		}
		if tree.SkipPackages && IsPackage(entry.Name) {
			if tree.OnPackage != nil {
				tree.OnPackage(filepath.Join(next.dir, entry.Name))
			}
			return true
		}
		// Stay on the tree's device: other devices are mount points and
		// belong to somebody else's scan.
		if entry.Dev != next.dev {
			return true
		}

		key := dirKey{dev: entry.Dev, fileID: entry.FileID}
		p.mu.Lock()
		if _, seen := tree.visited[key]; !seen {
			tree.visited[key] = struct{}{}
			tree.pending++
			p.active++
			p.queue = append(p.queue, &job{tree: tree, dir: filepath.Join(next.dir, entry.Name), dev: entry.Dev})
			p.cond.Signal()
		}
		p.mu.Unlock()
		return true
	})
	if err != nil {
		// A directory that vanished mid-walk is not worth reporting; any
		// other failure is counted as a read error.
		if !errors.Is(err, fs.ErrNotExist) && p.ctx.Err() == nil {
			tree.errs.Add(1)
		}
		if errors.Is(err, fs.ErrPermission) {
			tree.denied.Store(true)
		}
		// A failure to read the root itself means the whole tree could not
		// be measured; inner failures only mean the totals are partial.
		if next.dir == tree.Path {
			tree.rootErr = err
		}
	}
}
