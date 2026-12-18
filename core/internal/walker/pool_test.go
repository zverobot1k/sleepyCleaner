package walker

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"golang.org/x/sys/unix"
)

func allocatedBytes(t *testing.T, path string) int64 {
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

func measureAll(t *testing.T, trees ...*Tree) []Totals {
	t.Helper()
	pool := NewPool(context.Background(), 4)
	defer pool.Close()

	totals := make([]Totals, len(trees))
	for i, tree := range trees {
		totals[i] = Totals{}
		tree.OnDone = func(_ *Tree, got Totals) { totals[i] = got }
		pool.Measure(tree)
	}
	pool.Wait()
	return totals
}

func TestMeasureDirectorySumsAllocatedBlocks(t *testing.T) {
	dir := t.TempDir()
	first := filepath.Join(dir, "a.bin")
	second := filepath.Join(dir, "sub", "b.bin")
	third := filepath.Join(dir, "sub", "deep", "c.bin")
	mustWriteFile(t, first, 3000)
	mustWriteFile(t, second, 7000)
	mustWriteFile(t, third, 1000)

	oldest := time.Date(2019, 3, 4, 5, 6, 7, 0, time.UTC)
	newest := time.Date(2023, 5, 6, 7, 8, 9, 0, time.UTC)
	middle := time.Date(2021, 1, 2, 3, 4, 5, 0, time.UTC)
	for path, moment := range map[string]time.Time{first: middle, second: newest, third: oldest} {
		if err := os.Chtimes(path, moment, moment); err != nil {
			t.Fatalf("chtimes %s: %v", path, err)
		}
	}

	totals := measureAll(t, &Tree{Path: dir})[0]

	wantBytes := allocatedBytes(t, first) + allocatedBytes(t, second) + allocatedBytes(t, third)
	if totals.Bytes != wantBytes {
		t.Errorf("Bytes = %d, want %d", totals.Bytes, wantBytes)
	}
	if totals.Files != 3 {
		t.Errorf("Files = %d, want 3", totals.Files)
	}
	if totals.Modified != newest.Unix() {
		t.Errorf("Modified = %d, want %d (newest file)", totals.Modified, newest.Unix())
	}
	if totals.Err != nil || totals.Errors != 0 || totals.Denied {
		t.Errorf("unexpected problems: %+v", totals)
	}
}

func TestMeasureSingleFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "single.bin")
	mustWriteFile(t, path, 9000)

	totals := measureAll(t, &Tree{Path: path})[0]

	if totals.Bytes != allocatedBytes(t, path) || totals.Files != 1 {
		t.Errorf("got %+v, want one file of %d bytes", totals, allocatedBytes(t, path))
	}
}

func TestMeasureMissingRootReportsNotExist(t *testing.T) {
	totals := measureAll(t, &Tree{Path: filepath.Join(t.TempDir(), "missing")})[0]

	if !errors.Is(totals.Err, fs.ErrNotExist) {
		t.Fatalf("Err = %v, want fs.ErrNotExist", totals.Err)
	}
	if totals.Bytes != 0 || totals.Files != 0 {
		t.Errorf("missing root must add nothing, got %+v", totals)
	}
}

func TestMeasureNeverFollowsSymlinks(t *testing.T) {
	outside := filepath.Join(t.TempDir(), "outside.bin")
	mustWriteFile(t, outside, 50_000)
	dir := filepath.Join(t.TempDir(), "tree")
	inside := filepath.Join(dir, "inside.bin")
	mustWriteFile(t, inside, 1000)
	link := filepath.Join(dir, "link-to-outside")
	mustSymlink(t, outside, link)
	linkDir := filepath.Join(dir, "link-to-parent")
	mustSymlink(t, filepath.Dir(outside), linkDir)

	totals := measureAll(t, &Tree{Path: dir})[0]

	wantBytes := allocatedBytes(t, inside) + allocatedBytes(t, link) + allocatedBytes(t, linkDir)
	if totals.Bytes != wantBytes {
		t.Errorf("Bytes = %d, want %d (only the links themselves, never their targets)", totals.Bytes, wantBytes)
	}
	if totals.Files != 3 {
		t.Errorf("Files = %d, want 3", totals.Files)
	}
}

func TestMeasureCountsHardLinksOncePerSeenSet(t *testing.T) {
	dir := t.TempDir()
	original := filepath.Join(dir, "original.bin")
	mustWriteFile(t, original, 20_000)
	link := filepath.Join(dir, "nested", "hardlink.bin")
	if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.Link(original, link); err != nil {
		t.Fatalf("link: %v", err)
	}

	withDedupe := measureAll(t, &Tree{Path: dir, Seen: newSeenSet()})[0]
	if withDedupe.Files != 1 || withDedupe.Bytes != allocatedBytes(t, original) {
		t.Errorf("with dedupe: got %+v, want one file of %d bytes", withDedupe, allocatedBytes(t, original))
	}

	withoutDedupe := measureAll(t, &Tree{Path: dir})[0]
	if withoutDedupe.Files != 2 || withoutDedupe.Bytes != 2*allocatedBytes(t, original) {
		t.Errorf("without dedupe: got %+v, want two entries", withoutDedupe)
	}
}

func TestMeasureSkipHidden(t *testing.T) {
	dir := t.TempDir()
	visible := filepath.Join(dir, "visible.bin")
	hidden := filepath.Join(dir, ".hidden.bin")
	hiddenDirFile := filepath.Join(dir, ".git", "objects.bin")
	mustWriteFile(t, visible, 2000)
	mustWriteFile(t, hidden, 4000)
	mustWriteFile(t, hiddenDirFile, 8000)

	totals := measureAll(t, &Tree{Path: dir, SkipHidden: true})[0]

	if totals.Bytes != allocatedBytes(t, visible) || totals.Files != 1 {
		t.Errorf("SkipHidden: got %+v, want only visible.bin (%d bytes)", totals, allocatedBytes(t, visible))
	}
}

func TestMeasurePackagesAreReportedNotWalked(t *testing.T) {
	dir := t.TempDir()
	outside := filepath.Join(dir, "notes.txt")
	mustWriteFile(t, outside, 2000)
	library := filepath.Join(dir, "Photos Library.photoslibrary", "originals")
	inside := filepath.Join(library, "IMG_0001.HEIC")
	mustWriteFile(t, inside, 30_000)

	var (
		mu       sync.Mutex
		reported []string
	)
	totals := measureAll(t, &Tree{
		Path:         dir,
		SkipPackages: true,
		OnPackage: func(path string) {
			mu.Lock()
			reported = append(reported, path)
			mu.Unlock()
		},
	})[0]

	if totals.Bytes != allocatedBytes(t, outside) || totals.Files != 1 {
		t.Errorf("parent totals = %+v, want only the loose file", totals)
	}
	if len(reported) != 1 || reported[0] != filepath.Join(dir, "Photos Library.photoslibrary") {
		t.Fatalf("OnPackage calls = %v, want the photo library", reported)
	}

	packageTotals := measureAll(t, &Tree{Path: reported[0]})[0]
	if packageTotals.Bytes != allocatedBytes(t, inside) || packageTotals.Files != 1 {
		t.Errorf("package totals = %+v, want its contents measured on demand", packageTotals)
	}
}

func TestMeasureReportsDeniedSubdirectory(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := t.TempDir()
	open := filepath.Join(dir, "open.bin")
	lockedFile := filepath.Join(dir, "locked", "secret.bin")
	mustWriteFile(t, open, 1000)
	mustWriteFile(t, lockedFile, 9000)
	locked := filepath.Dir(lockedFile)
	if err := os.Chmod(locked, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(locked, 0o755) })

	totals := measureAll(t, &Tree{Path: dir})[0]

	if totals.Bytes != allocatedBytes(t, open) || totals.Files != 1 {
		t.Errorf("readable file must still be counted, got %+v", totals)
	}
	if !totals.Denied || totals.Errors == 0 {
		t.Errorf("locked directory must be reported: %+v", totals)
	}
}

func TestMeasureDeniedRootReportsError(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root ignores directory permissions")
	}
	dir := filepath.Join(t.TempDir(), "locked")
	mustWriteFile(t, filepath.Join(dir, "secret.bin"), 4000)
	if err := os.Chmod(dir, 0o000); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

	totals := measureAll(t, &Tree{Path: dir})[0]

	if !errors.Is(totals.Err, fs.ErrPermission) {
		t.Fatalf("Err = %v, want fs.ErrPermission", totals.Err)
	}
	if !totals.Denied {
		t.Error("Denied = false, want true for an unreadable root")
	}
	if totals.Bytes != 0 || totals.Files != 0 {
		t.Errorf("unreadable root must add nothing, got %+v", totals)
	}
}

func TestPoolMeasuresManyTreesConcurrently(t *testing.T) {
	const (
		trees        = 60
		filesPerTree = 25
	)
	root := t.TempDir()
	wantBytes := make([]int64, trees)
	requests := make([]*Tree, trees)
	for i := 0; i < trees; i++ {
		treeDir := filepath.Join(root, fmt.Sprintf("tree-%02d", i))
		for j := 0; j < filesPerTree; j++ {
			path := filepath.Join(treeDir, fmt.Sprintf("dir-%d", j%5), fmt.Sprintf("file-%d.bin", j))
			mustWriteFile(t, path, 512*(1+(i+j)%4))
			wantBytes[i] += allocatedBytes(t, path)
		}
		requests[i] = &Tree{Path: treeDir}
	}

	var callbacks atomic.Int64
	pool := NewPool(context.Background(), 6)
	defer pool.Close()
	got := make([]Totals, trees)
	for i, tree := range requests {
		tree.OnDone = func(_ *Tree, totals Totals) {
			got[i] = totals
			callbacks.Add(1)
		}
		pool.Measure(tree)
	}
	pool.Wait()

	if callbacks.Load() != trees {
		t.Fatalf("OnDone called %d times, want %d", callbacks.Load(), trees)
	}
	for i := range requests {
		if got[i].Bytes != wantBytes[i] || got[i].Files != filesPerTree {
			t.Errorf("tree %d: got %d bytes / %d files, want %d / %d",
				i, got[i].Bytes, got[i].Files, wantBytes[i], filesPerTree)
		}
	}
}

func TestPoolWaitCoversTreesStartedFromCallbacks(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "nested.bin")
	mustWriteFile(t, path, 3000)

	pool := NewPool(context.Background(), 1) // one worker: a deadlock would hang here
	defer pool.Close()

	var nestedTotals Totals
	nestedDone := false
	pool.Measure(&Tree{
		Path: dir,
		OnDone: func(*Tree, Totals) {
			pool.Measure(&Tree{
				Path: path,
				OnDone: func(_ *Tree, totals Totals) {
					nestedTotals = totals
					nestedDone = true
				},
			})
		},
	})
	pool.Wait()

	if !nestedDone {
		t.Fatal("Wait returned before the tree started from OnDone finished")
	}
	if nestedTotals.Bytes != allocatedBytes(t, path) {
		t.Errorf("nested totals = %+v", nestedTotals)
	}
}

func TestPoolStopsQuicklyWhenContextIsCancelled(t *testing.T) {
	dir := t.TempDir()
	for i := 0; i < 20; i++ {
		for j := 0; j < 20; j++ {
			mustWriteFile(t, filepath.Join(dir, fmt.Sprintf("d%02d", i), fmt.Sprintf("f%02d.bin", j)), 256)
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	pool := NewPool(ctx, 4)
	defer pool.Close()

	done := make(chan Totals, 1)
	pool.Measure(&Tree{Path: dir, OnDone: func(_ *Tree, totals Totals) { done <- totals }})
	pool.Wait()

	select {
	case totals := <-done:
		if totals.Files != 0 {
			t.Errorf("cancelled walk still counted %d files", totals.Files)
		}
	case <-time.After(time.Second):
		t.Fatal("cancelled pool did not finish")
	}
}

// newSeenSet returns a hard-link dedupe function for a single test.
func newSeenSet() func(dev uint32, fileID uint64) bool {
	var (
		mu   sync.Mutex
		seen = make(map[dirKey]struct{})
	)
	return func(dev uint32, fileID uint64) bool {
		mu.Lock()
		defer mu.Unlock()
		key := dirKey{dev: dev, fileID: fileID}
		if _, ok := seen[key]; ok {
			return true
		}
		seen[key] = struct{}{}
		return false
	}
}

func unixEACCES() error {
	return unix.EACCES
}
