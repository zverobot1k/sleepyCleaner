package walker

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fixture creates a small directory tree with a real file, a subdirectory,
// a hidden file and a symlink pointing at an outside file.
func fixture(t *testing.T) (dir string, outside string) {
	t.Helper()
	base := t.TempDir()
	dir = filepath.Join(base, "dir")
	outside = filepath.Join(base, "outside.txt")
	mustWriteFile(t, outside, 4096)
	mustWriteFile(t, filepath.Join(dir, "a.txt"), 5000)
	mustWriteFile(t, filepath.Join(dir, ".hidden"), 100)
	mustWriteFile(t, filepath.Join(dir, "sub", "b.txt"), 128)
	mustSymlink(t, filepath.Join(dir, "a.txt"), filepath.Join(dir, "link"))
	return dir, outside
}

func mustWriteFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", path, err)
	}
	data := make([]byte, size)
	for i := range data {
		data[i] = byte('a' + i%26)
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write %s: %v", path, err)
	}
}

func mustSymlink(t *testing.T, target, link string) {
	t.Helper()
	if err := os.Symlink(target, link); err != nil {
		t.Fatalf("symlink %s: %v", link, err)
	}
}

func collectDir(t *testing.T, dir string) map[string]Entry {
	t.Helper()
	entries := make(map[string]Entry)
	err := ReadDir(dir, func(entry Entry) bool {
		entries[entry.Name] = entry
		return true
	})
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", dir, err)
	}
	return entries
}

func TestReadDirReportsKindsSizesAndTimes(t *testing.T) {
	dir, _ := fixture(t)

	entries := collectDir(t, dir)

	// a.txt, .hidden, link and the subdirectory itself; b.txt lives one
	// level deeper and must not be listed here.
	if len(entries) != 4 {
		t.Fatalf("want 4 entries, got %d: %v", len(entries), entries)
	}

	file, ok := entries["a.txt"]
	if !ok {
		t.Fatal("a.txt is missing")
	}
	if file.Kind != KindFile {
		t.Errorf("a.txt kind = %d, want KindFile", file.Kind)
	}
	if file.Size != 5000 {
		t.Errorf("a.txt size = %d, want 5000", file.Size)
	}
	if file.Alloc <= 0 || file.Alloc%512 != 0 {
		t.Errorf("a.txt allocated size = %d, want a positive multiple of 512", file.Alloc)
	}
	if file.NLink != 1 {
		t.Errorf("a.txt link count = %d, want 1", file.NLink)
	}
	if file.Dev == 0 || file.FileID == 0 {
		t.Errorf("a.txt device/file id missing: dev=%d fileID=%d", file.Dev, file.FileID)
	}
	if file.ModTime < time.Now().Add(-time.Hour).Unix() {
		t.Errorf("a.txt modification time looks wrong: %d", file.ModTime)
	}

	if sub := entries["sub"]; sub.Kind != KindDir || sub.Dev == 0 || sub.FileID == 0 {
		t.Errorf("sub = %+v, want a directory with device and file id", sub)
	}
	if link := entries["link"]; link.Kind != KindSymlink {
		t.Errorf("link kind = %d, want KindSymlink", link.Kind)
	}
	if _, ok := entries[".hidden"]; !ok {
		t.Error("hidden entries must be reported; filtering is the caller's job")
	}
}

func TestReadDirStopsWhenCallbackReturnsFalse(t *testing.T) {
	dir, _ := fixture(t)

	seen := 0
	err := ReadDir(dir, func(Entry) bool {
		seen++
		return false
	})

	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if seen != 1 {
		t.Fatalf("callback called %d times after returning false, want 1", seen)
	}
}

func TestReadDirErrors(t *testing.T) {
	t.Run("missing directory", func(t *testing.T) {
		err := ReadDir(filepath.Join(t.TempDir(), "nope"), func(Entry) bool { return true })
		if !errors.Is(err, fs.ErrNotExist) {
			t.Fatalf("want fs.ErrNotExist, got %v", err)
		}
	})

	t.Run("regular file", func(t *testing.T) {
		path := filepath.Join(t.TempDir(), "file.txt")
		mustWriteFile(t, path, 10)
		err := ReadDir(path, func(Entry) bool { return true })
		if err == nil {
			t.Fatal("want an error for a regular file, got nil")
		}
	})

	t.Run("permission denied", func(t *testing.T) {
		if os.Geteuid() == 0 {
			t.Skip("root ignores directory permissions")
		}
		dir := filepath.Join(t.TempDir(), "locked")
		if err := os.Mkdir(dir, 0o000); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		t.Cleanup(func() { _ = os.Chmod(dir, 0o755) })

		err := ReadDir(dir, func(Entry) bool { return true })
		if !errors.Is(err, fs.ErrPermission) {
			t.Fatalf("want fs.ErrPermission, got %v", err)
		}
	})
}

func TestReadDirFallbackMatchesBulkEnumeration(t *testing.T) {
	dir, _ := fixture(t)

	bulk := collectDir(t, dir)
	fallback := make(map[string]Entry)
	err := readDirFallback(dir, func(entry Entry) bool {
		fallback[entry.Name] = entry
		return true
	})
	if err != nil {
		t.Fatalf("readDirFallback: %v", err)
	}

	if len(fallback) != len(bulk) {
		t.Fatalf("fallback returned %d entries, bulk returned %d", len(fallback), len(bulk))
	}
	for name, want := range bulk {
		got, ok := fallback[name]
		if !ok {
			t.Errorf("fallback is missing %q", name)
			continue
		}
		if got.Kind != want.Kind || got.ModTime != want.ModTime {
			t.Errorf("%s: fallback %+v does not match bulk %+v", name, got, want)
		}
		if want.Kind == KindDir {
			// Bulk enumeration asks for no directory attributes, so a
			// directory has only its identity and time.
			continue
		}
		if got.Size != want.Size || got.Alloc != want.Alloc {
			t.Errorf("%s: fallback size %+v does not match bulk %+v", name, got, want)
		}
		if want.Kind == KindFile && (got.FileID != want.FileID || got.NLink != want.NLink || got.Dev != want.Dev) {
			t.Errorf("%s: fallback identity %+v does not match bulk %+v", name, got, want)
		}
	}
}

func TestParseEntryRejectsGarbageWithoutPanicking(t *testing.T) {
	inputs := [][]byte{
		nil,
		{},
		make([]byte, 3),
		make([]byte, 24),
		{0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff, 0xff},
	}
	// A record that claims a name far outside its own bounds.
	outOfBounds := make([]byte, 32)
	outOfBounds[0] = 32
	outOfBounds[4] = 1 // ATTR_CMN_NAME returned
	outOfBounds[24] = 0x7f
	outOfBounds[28] = 0x7f
	inputs = append(inputs, outOfBounds)

	for i, input := range inputs {
		if _, ok := parseEntry(input); ok {
			t.Errorf("input %d: garbage was accepted as a valid entry", i)
		}
	}
}

func TestIsPackage(t *testing.T) {
	tests := map[string]bool{
		"Photos Library.photoslibrary": true,
		"Xcode.app":                    true,
		"Ubuntu.utm":                   true,
		"Project.xcodeproj":            true,
		"notes.txt":                    false,
		"folder":                       false,
		"archive.zip":                  false,
		"":                             false,
	}
	for name, want := range tests {
		if got := IsPackage(name); got != want {
			t.Errorf("IsPackage(%q) = %v, want %v", name, got, want)
		}
	}
}

func TestPathErrorSupportsErrorsIs(t *testing.T) {
	err := pathError("open", "/x", unixEACCES())
	if !errors.Is(err, fs.ErrPermission) {
		t.Fatalf("want fs.ErrPermission, got %v", err)
	}
	if !strings.Contains(err.Error(), "/x") {
		t.Fatalf("error %q does not mention the path", err)
	}
}
