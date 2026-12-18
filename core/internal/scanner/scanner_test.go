package scanner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"syscall"
	"testing"
	"time"

	"github.com/zverobot1k/sleepyCleaner/core/internal/protocol"
	"github.com/zverobot1k/sleepyCleaner/core/internal/rules"
)

func writeFile(t *testing.T, path string, size int) int64 {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	if err := os.WriteFile(path, bytes.Repeat([]byte{0x5a}, size), 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
	return allocatedSize(t, path)
}

func allocatedSize(t *testing.T, path string) int64 {
	t.Helper()
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat %s: %v", path, err)
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		t.Fatalf("unexpected stat type for %s", path)
	}
	return stat.Blocks * 512
}

func collect(t *testing.T, cfg Config) ([]protocol.Event, protocol.Summary) {
	t.Helper()
	if cfg.Workers == 0 {
		cfg.Workers = 3
	}
	if cfg.ProgressInterval == 0 {
		cfg.ProgressInterval = time.Hour
	}
	var events []protocol.Event
	summary, err := Run(context.Background(), cfg, func(event protocol.Event) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	return events, summary
}

func itemsByID(t *testing.T, events []protocol.Event) map[string]protocol.Item {
	t.Helper()
	items := make(map[string]protocol.Item)
	for _, event := range events {
		if event.Ev != protocol.EvItem {
			continue
		}
		if event.Item == nil {
			t.Fatal("item event without an item payload")
		}
		if _, duplicate := items[event.Item.ID]; duplicate {
			t.Fatalf("item %q was emitted twice", event.Item.ID)
		}
		items[event.Item.ID] = *event.Item
	}
	return items
}

func checkEventSequence(t *testing.T, events []protocol.Event, scanID string) protocol.Summary {
	t.Helper()
	if len(events) < 2 {
		t.Fatalf("want at least started and done, got %d events", len(events))
	}
	if events[0].Ev != protocol.EvStarted || events[len(events)-1].Ev != protocol.EvDone {
		t.Fatalf("events must start with started and end with done, got %s ... %s",
			events[0].Ev, events[len(events)-1].Ev)
	}
	for i, event := range events {
		if event.Version != protocol.Version {
			t.Errorf("event %d has version %d", i, event.Version)
		}
		if event.ScanID != scanID {
			t.Errorf("event %d (%s) has scanID %q, want %q", i, event.Ev, event.ScanID, scanID)
		}
	}
	summary := events[len(events)-1].Summary
	if summary == nil {
		t.Fatal("done event has no summary")
	}
	return *summary
}

func TestRunReportsCachesLogsTrashAndRunningApps(t *testing.T) {
	home := t.TempDir()
	exampleBytes := writeFile(t, filepath.Join(home, "Library", "Caches", "com.example.App", "cache.bin"), 10_000)
	runningBytes := writeFile(t, filepath.Join(home, "Library", "Caches", "com.running.App", "cache.bin"), 5_000)
	writeFile(t, filepath.Join(home, "Library", "Caches", "SomeFile.txt"), 4_000)
	writeFile(t, filepath.Join(home, "Library", "Caches", ".Hidden", "cache.bin"), 4_000)
	logBytes := writeFile(t, filepath.Join(home, "Library", "Logs", "App", "app.log"), 3_000)
	writeFile(t, filepath.Join(home, "Library", "Logs", ".hidden.log"), 2_000)
	trashBytes := writeFile(t, filepath.Join(home, ".Trash", "old.bin"), 7_000)
	derivedBytes := writeFile(t, filepath.Join(home, "Library", "Developer", "Xcode", "DerivedData", "Proj", "Build", "x.o"), 6_000)
	npmBytes := writeFile(t, filepath.Join(home, ".npm", "_cacache", "blob"), 4_000)

	events, summary := collect(t, Config{
		ScanID:      "scan-1",
		Home:        home,
		RunningApps: []string{"com.running.App"},
	})
	gotSummary := checkEventSequence(t, events, "scan-1")
	if !reflect.DeepEqual(gotSummary, summary) {
		t.Errorf("returned summary differs from the done event summary")
	}

	items := itemsByID(t, events)
	if len(items) != 6 {
		t.Fatalf("want 6 items, got %d: %v", len(items), items)
	}

	example := items["app-caches:com.example.App"]
	if example.Risk != protocol.RiskSafe || example.Group != protocol.GroupCaches ||
		example.RuleID != rules.AppCaches || example.BundleID != "com.example.App" ||
		example.Name != "com.example.App" || example.Bytes != exampleBytes || example.Files != 1 ||
		example.Note != "" {
		t.Errorf("unexpected safe app cache: %+v", example)
	}
	if example.Path != filepath.Join(home, "Library", "Caches", "com.example.App") {
		t.Errorf("app cache path = %q", example.Path)
	}

	running := items["app-caches:com.running.App"]
	if running.Risk != protocol.RiskReview || running.Note != rules.NoteAppRunning || running.Bytes != runningBytes {
		t.Errorf("unexpected running app cache: %+v", running)
	}

	logs := items["user-logs:App"]
	if logs.Risk != protocol.RiskSafe || logs.Group != protocol.GroupLogs || logs.Bytes != logBytes || logs.Files != 1 {
		t.Errorf("unexpected logs item: %+v", logs)
	}

	trash := items["trash"]
	if trash.Risk != protocol.RiskReview || trash.Group != protocol.GroupTrash || trash.Bytes != trashBytes || trash.Files != 1 {
		t.Errorf("unexpected trash item: %+v", trash)
	}

	derived := items["xcode-derived-data"]
	if derived.Risk != protocol.RiskSafe || derived.Group != protocol.GroupDeveloper || derived.Bytes != derivedBytes {
		t.Errorf("unexpected derived data item: %+v", derived)
	}

	npm := items["npm-cache"]
	if npm.Risk != protocol.RiskSafe || npm.Group != protocol.GroupDeveloper || npm.Bytes != npmBytes {
		t.Errorf("unexpected npm cache item: %+v", npm)
	}

	if summary.Cancelled {
		t.Error("summary says cancelled, want false")
	}
	if summary.ItemsFound != len(items) {
		t.Errorf("ItemsFound = %d, want %d", summary.ItemsFound, len(items))
	}
	if summary.BytesSafe != exampleBytes+logBytes+derivedBytes+npmBytes {
		t.Errorf("BytesSafe = %d, want %d", summary.BytesSafe, exampleBytes+logBytes+derivedBytes+npmBytes)
	}
	if summary.BytesReview != runningBytes+trashBytes {
		t.Errorf("BytesReview = %d, want %d", summary.BytesReview, runningBytes+trashBytes)
	}
	if summary.BytesDangerous != 0 {
		t.Errorf("BytesDangerous = %d, want 0", summary.BytesDangerous)
	}
	if summary.FilesScanned != 6 {
		t.Errorf("FilesScanned = %d, want 6", summary.FilesScanned)
	}
	if summary.InaccessibleCount != 0 || len(summary.Inaccessible) != 0 {
		t.Errorf("unexpected inaccessible locations: %+v", summary.Inaccessible)
	}
	for _, event := range events {
		if event.Ev == protocol.EvProgress {
			t.Error("progress events must be throttled, not sent for an hour-long interval")
		}
	}
}

func TestRunReportsInaccessibleLocations(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	home := t.TempDir()
	archives := filepath.Join(home, "Library", "Developer", "Xcode", "Archives")
	writeFile(t, filepath.Join(archives, "old.xcarchive", "file"), 5_000)
	desktop := filepath.Join(home, "Desktop")
	writeFile(t, filepath.Join(desktop, "secret.bin"), 5_000)
	for _, dir := range []string{archives, desktop} {
		if err := os.Chmod(dir, 0o000); err != nil {
			t.Fatalf("chmod %s: %v", dir, err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })
	}

	events, summary := collect(t, Config{ScanID: "scan-denied", Home: home})
	checkEventSequence(t, events, "scan-denied")

	if summary.ItemsFound != 0 {
		t.Errorf("ItemsFound = %d, want 0: unreadable locations must not become items", summary.ItemsFound)
	}
	if summary.InaccessibleCount != 2 || len(summary.Inaccessible) != 2 {
		t.Fatalf("Inaccessible = %+v (count %d), want 2 locations", summary.Inaccessible, summary.InaccessibleCount)
	}
	got := make(map[string]bool)
	for _, location := range summary.Inaccessible {
		got[location.RuleID+"|"+location.Path] = true
	}
	for _, want := range []string{
		rules.XcodeArchives + "|" + archives,
		rules.LargeFile + "|" + desktop,
	} {
		if !got[want] {
			t.Errorf("inaccessible locations %v do not include %q", got, want)
		}
	}
}

func TestRunFindsBrowserProfileCachesOnly(t *testing.T) {
	home := t.TempDir()
	chromeDefault := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Default")
	cacheBytes := writeFile(t, filepath.Join(chromeDefault, "Cache", "data_0"), 6_000)
	codeCacheBytes := writeFile(t, filepath.Join(chromeDefault, "Code Cache", "js", "index"), 2_000)
	writeFile(t, filepath.Join(chromeDefault, "Cookies"), 3_000)
	writeFile(t, filepath.Join(chromeDefault, "History"), 3_000)

	chromeSecond := filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "Profile 1")
	secondBytes := writeFile(t, filepath.Join(chromeSecond, "GPUCache", "data_0"), 4_000)

	// A profile without any cache folder must not produce an item.
	writeFile(t, filepath.Join(home, "Library", "Application Support", "Google", "Chrome", "System Profile", "Preferences"), 4_000)
	// Hidden profiles are skipped.
	writeFile(t, filepath.Join(home, "Library", "Application Support", "Google", "Chrome", ".hidden", "Cache", "x"), 4_000)

	arcProfile := filepath.Join(home, "Library", "Application Support", "Arc", "User Data", "Default")
	arcBytes := writeFile(t, filepath.Join(arcProfile, "Service Worker", "CacheStorage", "entry"), 1_000)

	safariBytes := writeFile(t, filepath.Join(home, "Library", "Containers", "com.apple.Safari", "Data", "Library", "Caches", "WebKit", "data"), 2_500)

	events, summary := collect(t, Config{
		ScanID:      "scan-browsers",
		Home:        home,
		RunningApps: []string{"com.google.Chrome"},
	})
	checkEventSequence(t, events, "scan-browsers")

	items := itemsByID(t, events)
	if len(items) != 4 {
		t.Fatalf("want 4 items, got %d: %v", len(items), items)
	}

	first := items["browser-cache:com.google.Chrome:Default"]
	if first.RuleID != rules.BrowserCache || first.Group != protocol.GroupBrowsers ||
		first.Risk != protocol.RiskReview || first.Note != rules.NoteAppRunning ||
		first.BundleID != "com.google.Chrome" || first.Path != chromeDefault ||
		first.Bytes != cacheBytes+codeCacheBytes || first.Files != 2 {
		t.Errorf("unexpected first Chrome profile: %+v", first)
	}

	second := items["browser-cache:com.google.Chrome:Profile 1"]
	if second.Risk != protocol.RiskReview || second.Note != rules.NoteAppRunning || second.Bytes != secondBytes {
		t.Errorf("unexpected second Chrome profile: %+v", second)
	}

	arc := items["browser-cache:company.thebrowser.Browser:Default"]
	if arc.Risk != protocol.RiskSafe || arc.Note != "" || arc.Bytes != arcBytes || arc.Files != 1 {
		t.Errorf("unexpected Arc profile: %+v", arc)
	}

	safari := items["safari-container-cache"]
	if safari.Risk != protocol.RiskSafe || safari.BundleID != "com.apple.Safari" || safari.Bytes != safariBytes {
		t.Errorf("unexpected Safari cache: %+v", safari)
	}

	if summary.BytesReview != cacheBytes+codeCacheBytes+secondBytes {
		t.Errorf("BytesReview = %d, want %d", summary.BytesReview, cacheBytes+codeCacheBytes+secondBytes)
	}
	if summary.BytesSafe != arcBytes+safariBytes {
		t.Errorf("BytesSafe = %d, want %d", summary.BytesSafe, arcBytes+safariBytes)
	}
}

func TestRunFlagsSafariCacheWhileSafariRuns(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "Library", "Containers", "com.apple.Safari", "Data", "Library", "Caches", "data"), 2_500)

	events, _ := collect(t, Config{
		ScanID:      "scan-safari",
		Home:        home,
		RunningApps: []string{"com.apple.Safari"},
	})
	items := itemsByID(t, events)
	safari, ok := items["safari-container-cache"]
	if !ok {
		t.Fatalf("Safari cache item is missing: %v", items)
	}
	if safari.Risk != protocol.RiskReview || safari.Note != rules.NoteAppRunning {
		t.Errorf("running Safari cache = %+v, want review with app_running note", safari)
	}
}

func TestRunFindsLargeFilesAndPackages(t *testing.T) {
	home := t.TempDir()
	downloads := filepath.Join(home, "Downloads")
	videoBytes := writeFile(t, filepath.Join(downloads, "video.mov"), 8_000)
	installerBytes := writeFile(t, filepath.Join(downloads, "installer.dmg"), 20_000)
	writeFile(t, filepath.Join(downloads, "small.txt"), 10)
	writeFile(t, filepath.Join(downloads, ".hidden.bin"), 20_000)
	packageBinaryBytes := writeFile(t, filepath.Join(downloads, "Fake.app", "Contents", "MacOS", "fake"), 30_000)
	packageInfoBytes := writeFile(t, filepath.Join(downloads, "Fake.app", "Contents", "Info.plist"), 100)
	writeFile(t, filepath.Join(downloads, "Small.app", "Contents", "tiny"), 100)
	movieBytes := writeFile(t, filepath.Join(home, "Movies", "clip.mov"), 9_000)

	cfg := Config{ScanID: "scan-large", Home: home, LargeFileThreshold: 6_000}
	events, summary := collect(t, cfg)
	checkEventSequence(t, events, "scan-large")

	var largeItems []protocol.Item
	for _, event := range events {
		if event.Ev == protocol.EvItem && event.Item.RuleID == rules.LargeFile {
			largeItems = append(largeItems, *event.Item)
		}
	}
	if len(largeItems) != 4 {
		t.Fatalf("want 4 large items, got %d: %+v", len(largeItems), largeItems)
	}

	wantOrder := []protocol.Item{
		{
			Name: "Fake.app", Path: filepath.Join(downloads, "Fake.app"),
			Bytes: packageBinaryBytes + packageInfoBytes, Files: 2, Risk: protocol.RiskDangerous,
		},
		{
			Name: "installer.dmg", Path: filepath.Join(downloads, "installer.dmg"),
			Bytes: installerBytes, Files: 1, Risk: protocol.RiskReview,
		},
		{
			Name: "clip.mov", Path: filepath.Join(home, "Movies", "clip.mov"),
			Bytes: movieBytes, Files: 1, Risk: protocol.RiskDangerous,
		},
		{
			Name: "video.mov", Path: filepath.Join(downloads, "video.mov"),
			Bytes: videoBytes, Files: 1, Risk: protocol.RiskDangerous,
		},
	}
	for i, want := range wantOrder {
		got := largeItems[i]
		if got.Name != want.Name || got.Path != want.Path || got.Bytes != want.Bytes ||
			got.Files != want.Files || got.Risk != want.Risk || got.Group != protocol.GroupLargeFiles ||
			got.ID != rules.LargeFile+":"+want.Path {
			t.Errorf("large item %d = %+v, want %+v", i, got, want)
		}
	}
	if summary.LargeFilesOmitted != 0 {
		t.Errorf("LargeFilesOmitted = %d, want 0", summary.LargeFilesOmitted)
	}
	if summary.ItemsFound != 4 {
		t.Errorf("ItemsFound = %d, want 4", summary.ItemsFound)
	}
	if summary.BytesReview != installerBytes || summary.BytesDangerous != packageBinaryBytes+packageInfoBytes+videoBytes+movieBytes {
		t.Errorf("unexpected risk totals: %+v", summary)
	}

	// Only the biggest files are reported; the rest are counted as omitted.
	cfg.ScanID = "scan-large-limited"
	cfg.MaxLargeFiles = 2
	limitedEvents, limitedSummary := collect(t, cfg)
	limited := itemsByID(t, limitedEvents)
	if len(limited) != 2 || limitedSummary.ItemsFound != 2 {
		t.Fatalf("want 2 limited items, got %d (summary %d)", len(limited), limitedSummary.ItemsFound)
	}
	if limitedSummary.LargeFilesOmitted != 2 {
		t.Errorf("LargeFilesOmitted = %d, want 2", limitedSummary.LargeFilesOmitted)
	}
	if _, ok := limited[rules.LargeFile+":"+filepath.Join(downloads, "Fake.app")]; !ok {
		t.Errorf("biggest item missing from limited results: %v", limited)
	}
	if _, ok := limited[rules.LargeFile+":"+filepath.Join(downloads, "installer.dmg")]; !ok {
		t.Errorf("second biggest item missing from limited results: %v", limited)
	}
}

func TestRunStopsImmediatelyWhenContextIsAlreadyCancelled(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "Library", "Caches", "com.example.App", "cache.bin"), 8_000)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var events []protocol.Event
	summary, err := Run(ctx, Config{ScanID: "scan-cancel", Home: home, Workers: 2, ProgressInterval: time.Hour}, func(event protocol.Event) error {
		if event.Ev == protocol.EvStarted {
			cancel()
		}
		events = append(events, event)
		return nil
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	gotSummary := checkEventSequence(t, events, "scan-cancel")
	if !reflect.DeepEqual(gotSummary, summary) {
		t.Error("returned summary differs from the done event summary")
	}
	if !summary.Cancelled {
		t.Error("Cancelled = false, want true")
	}
	if summary.ItemsFound != 0 {
		t.Errorf("ItemsFound = %d, want 0 after immediate cancel", summary.ItemsFound)
	}
	if len(events) != 2 {
		t.Errorf("want started and done only, got %d events: %+v", len(events), events)
	}
}

func TestRunCancelMidScanKeepsTotalsConsistent(t *testing.T) {
	home := busyHome(t, 30, 20)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	var (
		events []protocol.Event
		items  int
	)
	summary, err := Run(ctx, Config{ScanID: "scan-mid", Home: home, Workers: 2, ProgressInterval: time.Hour}, func(event protocol.Event) error {
		events = append(events, event)
		if event.Ev == protocol.EvItem {
			items++
			cancel() // cancel as soon as the first finding is streamed
		}
		return nil
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	gotSummary := checkEventSequence(t, events, "scan-mid")
	if !reflect.DeepEqual(gotSummary, summary) {
		t.Error("returned summary differs from the done event summary")
	}
	if !summary.Cancelled {
		t.Error("Cancelled = false, want true")
	}
	if items == 0 {
		t.Error("expected at least one item before cancellation")
	}
	if summary.ItemsFound != items {
		t.Errorf("ItemsFound = %d, but %d item events were emitted", summary.ItemsFound, items)
	}
	var safe int64
	for _, event := range events {
		if event.Ev == protocol.EvItem && event.Item.Risk == protocol.RiskSafe {
			safe += event.Item.Bytes
		}
	}
	if summary.BytesSafe != safe {
		t.Errorf("BytesSafe = %d, want the sum of emitted items %d", summary.BytesSafe, safe)
	}
}

func TestRunEmitsThrottledProgress(t *testing.T) {
	home := busyHome(t, 40, 20)

	events, summary := collect(t, Config{
		ScanID:           "scan-progress",
		Home:             home,
		Workers:          2,
		ProgressInterval: 100 * time.Microsecond,
	})
	checkEventSequence(t, events, "scan-progress")

	progressEvents := 0
	var lastFiles int64 = -1
	for _, event := range events {
		if event.Ev != protocol.EvProgress {
			continue
		}
		progressEvents++
		if event.Progress == nil {
			t.Fatal("progress event without a progress payload")
		}
		if event.Progress.Files < lastFiles {
			t.Errorf("progress files went backwards: %d after %d", event.Progress.Files, lastFiles)
		}
		lastFiles = event.Progress.Files
		if event.Progress.Items > summary.ItemsFound {
			t.Errorf("progress items %d exceed final count %d", event.Progress.Items, summary.ItemsFound)
		}
	}
	if progressEvents == 0 {
		t.Fatal("no progress events were emitted during a multi-millisecond scan")
	}
	if lastFiles <= 0 {
		t.Errorf("progress never reported scanned files: %+v", summary)
	}
}

func TestRunReturnsEmitterError(t *testing.T) {
	home := t.TempDir()
	writeFile(t, filepath.Join(home, "Library", "Caches", "com.example.App", "cache.bin"), 8_000)

	writeFailure := errors.New("stdout closed")
	_, err := Run(context.Background(), Config{ScanID: "scan-fail", Home: home, ProgressInterval: time.Hour}, func(protocol.Event) error {
		return writeFailure
	})
	if !errors.Is(err, writeFailure) {
		t.Fatalf("Run error = %v, want %v", err, writeFailure)
	}
}

func TestRunWithEmptyHomeFindsNothing(t *testing.T) {
	events, summary := collect(t, Config{ScanID: "scan-empty", Home: t.TempDir()})
	checkEventSequence(t, events, "scan-empty")
	if summary.ItemsFound != 0 || summary.FilesScanned != 0 || summary.InaccessibleCount != 0 {
		t.Errorf("empty home must produce an empty summary, got %+v", summary)
	}
	if len(events) != 2 {
		t.Errorf("want started and done only, got %d events", len(events))
	}
}

// busyHome creates a fake home with many app cache folders, which gives
// cancellation and progress tests enough work to observe.
func busyHome(t *testing.T, caches, filesPerCache int) string {
	t.Helper()
	home := t.TempDir()
	for i := 0; i < caches; i++ {
		for j := 0; j < filesPerCache; j++ {
			path := filepath.Join(home, "Library", "Caches", fmt.Sprintf("com.example.App%02d", i), fmt.Sprintf("file-%02d.bin", j))
			if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
				t.Fatalf("mkdir: %v", err)
			}
			if err := os.WriteFile(path, []byte("data"), 0o644); err != nil {
				t.Fatalf("write: %v", err)
			}
		}
	}
	return home
}
