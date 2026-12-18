// Package walker measures files and directory trees quickly.
//
// Directories are enumerated with getattrlistbulk(2), which returns names,
// types, sizes and timestamps in batches without a syscall per entry. Symlinks
// are never followed, mount points are not crossed, and directory tasks are
// spread across a small worker pool so one huge tree does not stall a scan.
package walker

import (
	"path/filepath"
	"strings"
)

// Kind is the type of a directory entry.
type Kind uint8

const (
	KindFile    Kind = iota + 1 // regular file
	KindDir                     // directory
	KindSymlink                 // symbolic link; reported, never followed
	KindOther                   // sockets, devices, FIFOs
)

// Entry is one directory entry. Sizes are in bytes.
type Entry struct {
	Name    string
	Kind    Kind
	Dev     uint32
	FileID  uint64
	NLink   uint32
	Alloc   int64 // allocated bytes on disk
	Size    int64 // logical size
	ModTime int64 // newest modification time, Unix seconds
}

// packageExtensions lists directory suffixes that macOS treats as bundles:
// a photo library, an app or a virtual machine is one item for the user, not
// a folder full of internal files.
var packageExtensions = map[string]struct{}{
	".app": {}, ".appex": {}, ".band": {}, ".bundle": {}, ".fcpbundle": {},
	".framework": {}, ".imovielibrary": {}, ".kext": {}, ".key": {}, ".logicx": {},
	".musiclibrary": {}, ".numbers": {}, ".pages": {}, ".photoslibrary": {},
	".plugin": {}, ".prefpane": {}, ".rtfd": {}, ".service": {}, ".sketch": {},
	".sparsebundle": {}, ".theater": {}, ".tvlibrary": {}, ".utm": {},
	".workflow": {}, ".xcodeproj": {}, ".xcworkspace": {}, ".xpc": {},
}

// IsPackage reports whether name is a package bundle directory.
func IsPackage(name string) bool {
	_, ok := packageExtensions[strings.ToLower(filepath.Ext(name))]
	return ok
}
