package walker

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"sync"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

// Attribute selection for getattrlistbulk(2). ATTR_CMN_RETURNED_ATTRS makes
// the kernel put a bitmap of the attributes it actually returned first in
// every record, so attributes missing for an entry (for example file
// attributes of a directory) are skipped instead of shifting the record.
const (
	commonAttributes = unix.ATTR_CMN_RETURNED_ATTRS | unix.ATTR_CMN_NAME | unix.ATTR_CMN_DEVID |
		unix.ATTR_CMN_OBJTYPE | unix.ATTR_CMN_MODTIME | unix.ATTR_CMN_FILEID | unix.ATTR_CMN_ERROR
	fileAttributes = unix.ATTR_FILE_LINKCOUNT | unix.ATTR_FILE_ALLOCSIZE | unix.ATTR_FILE_DATALENGTH

	// attributeBitmapCount is ATTR_BIT_MAP_COUNT from <sys/attr.h>.
	attributeBitmapCount = 5
	bulkBufferBytes      = 64 * 1024
)

// Vnode types from <sys/vnode.h>, returned by ATTR_CMN_OBJTYPE.
const (
	vnodeRegular = 1
	vnodeDir     = 2
	vnodeSymlink = 5
)

var errStop = errors.New("walker: stop")

var bulkBuffers = sync.Pool{
	New: func() any {
		buffer := make([]byte, bulkBufferBytes)
		return &buffer
	},
}

// ReadDir calls fn for every entry of dir and stops early when fn returns
// false. Symlinks are reported as KindSymlink and never followed.
//
// A nil error means the directory was fully enumerated, including when fn
// stopped early. Errors are *os.PathError values, so errors.Is(err,
// fs.ErrPermission) and errors.Is(err, fs.ErrNotExist) work.
func ReadDir(dir string, fn func(Entry) bool) error {
	fd, err := unix.Open(dir, unix.O_RDONLY|unix.O_DIRECTORY|unix.O_CLOEXEC|unix.O_NOFOLLOW, 0)
	if err != nil {
		return pathError("open", dir, err)
	}
	defer unix.Close(fd)

	reported := false
	tracked := func(entry Entry) bool {
		reported = true
		return fn(entry)
	}

	err = readDirBulk(fd, tracked)
	if err == nil || errors.Is(err, errStop) {
		return nil
	}
	// Network shares and some FUSE file systems do not support bulk
	// enumeration. Fall back to readdir + lstat, but only when nothing has
	// been reported yet so that no entry is ever delivered twice.
	if !reported && isUnsupported(err) {
		return readDirFallback(dir, fn)
	}
	return pathError("readdir", dir, err)
}

// readDirBulk enumerates the open directory fd with getattrlistbulk(2).
func readDirBulk(fd int, fn func(Entry) bool) error {
	attributes := &unix.Attrlist{
		Bitmapcount: attributeBitmapCount,
		Commonattr:  commonAttributes,
		Fileattr:    fileAttributes,
	}
	defer runtime.KeepAlive(attributes)

	bufferPtr := bulkBuffers.Get().(*[]byte)
	defer bulkBuffers.Put(bufferPtr)
	buffer := *bufferPtr

	for {
		// getattrlistbulk returns the number of records written to buffer.
		// There is no libSystem wrapper for it that works without cgo, and
		// the helper is built with CGO_ENABLED=0 on purpose.
		//lint:ignore SA1019 raw getattrlistbulk(2) is the point of this loop
		count, _, errno := unix.Syscall6(unix.SYS_GETATTRLISTBULK,
			uintptr(fd), uintptr(unsafe.Pointer(attributes)),
			uintptr(unsafe.Pointer(&buffer[0])), uintptr(len(buffer)), 0, 0)
		if errno != 0 {
			return errno
		}
		if count == 0 {
			return nil
		}

		offset := 0
		for i := uintptr(0); i < count; i++ {
			if offset+4 > len(buffer) {
				return unix.EIO
			}
			size := int(binary.LittleEndian.Uint32(buffer[offset:]))
			if size < 4 || offset+size > len(buffer) {
				return unix.EIO
			}
			if entry, ok := parseEntry(buffer[offset : offset+size]); ok {
				if !fn(entry) {
					return errStop
				}
			}
			offset += size
		}
	}
}

// parseEntry decodes one getattrlistbulk record:
//
//	uint32 length; attribute_set_t returned (common, volume, directory,
//	file, fork); common attributes in ascending bit order; file attributes in
//	ascending bit order; int32 error last.
//
// String attributes are attrreference_t values: a signed offset from the
// reference field itself plus a length. Names include their trailing NUL.
func parseEntry(record []byte) (Entry, bool) {
	var entry Entry
	recordCursor := recordCursor{data: record, pos: 4}

	common, ok := recordCursor.u32()
	ok = ok && recordCursor.skip(4) // volume attributes: none requested
	ok = ok && recordCursor.skip(4) // directory attributes: none requested
	file, fileOK := recordCursor.u32()
	ok = ok && fileOK && recordCursor.skip(4) // fork attributes: none requested
	if !ok {
		return Entry{}, false
	}

	if common&unix.ATTR_CMN_NAME != 0 {
		fieldStart := recordCursor.pos
		offset, offsetOK := recordCursor.u32()
		length, lengthOK := recordCursor.u32()
		if !offsetOK || !lengthOK {
			return Entry{}, false
		}
		start := fieldStart + int(int32(offset))
		end := start + int(length)
		if start < 0 || end > len(record) || start > end {
			return Entry{}, false
		}
		entry.Name = string(bytes.TrimRight(record[start:end], "\x00"))
	}
	if common&unix.ATTR_CMN_DEVID != 0 {
		dev, devOK := recordCursor.u32()
		if !devOK {
			return Entry{}, false
		}
		entry.Dev = dev
	}
	if common&unix.ATTR_CMN_OBJTYPE != 0 {
		objectType, typeOK := recordCursor.u32()
		if !typeOK {
			return Entry{}, false
		}
		entry.Kind = kindFromVnode(objectType)
	}
	if common&unix.ATTR_CMN_MODTIME != 0 {
		seconds, secondsOK := recordCursor.u64()
		if !secondsOK || !recordCursor.skip(8) { // skip nanoseconds
			return Entry{}, false
		}
		entry.ModTime = int64(seconds)
	}
	if common&unix.ATTR_CMN_FILEID != 0 {
		fileID, fileIDOK := recordCursor.u64()
		if !fileIDOK {
			return Entry{}, false
		}
		entry.FileID = fileID
	}

	// File attributes are present only for non-directories. The kernel
	// reports them after the common attributes, in ascending bit order.
	if file&unix.ATTR_FILE_LINKCOUNT != 0 {
		linkCount, linkOK := recordCursor.u32()
		if !linkOK {
			return Entry{}, false
		}
		entry.NLink = linkCount
	}
	if file&unix.ATTR_FILE_ALLOCSIZE != 0 {
		allocSize, allocOK := recordCursor.u64()
		if !allocOK {
			return Entry{}, false
		}
		entry.Alloc = int64(allocSize)
	}
	if file&unix.ATTR_FILE_DATALENGTH != 0 {
		dataLength, lengthOK := recordCursor.u64()
		if !lengthOK {
			return Entry{}, false
		}
		entry.Size = int64(dataLength)
	}

	// ATTR_CMN_ERROR is the exception to ascending order: the kernel writes
	// it after every other attribute. A non-zero value means the entry could
	// not be described fully; skipping it is safer than guessing.
	if common&unix.ATTR_CMN_ERROR != 0 {
		entryError, errorOK := recordCursor.u32()
		if !errorOK || entryError != 0 {
			return Entry{}, false
		}
	}
	if entry.Name == "" || entry.Kind == 0 {
		return Entry{}, false
	}
	return entry, true
}

// recordCursor reads little-endian fields from one record with bounds checks,
// so a malformed kernel buffer can never panic the helper.
type recordCursor struct {
	data []byte
	pos  int
}

func (c *recordCursor) u32() (uint32, bool) {
	if c.pos < 0 || c.pos+4 > len(c.data) {
		return 0, false
	}
	value := binary.LittleEndian.Uint32(c.data[c.pos:])
	c.pos += 4
	return value, true
}

func (c *recordCursor) u64() (uint64, bool) {
	if c.pos < 0 || c.pos+8 > len(c.data) {
		return 0, false
	}
	value := binary.LittleEndian.Uint64(c.data[c.pos:])
	c.pos += 8
	return value, true
}

func (c *recordCursor) skip(n int) bool {
	if c.pos < 0 || c.pos+n > len(c.data) {
		return false
	}
	c.pos += n
	return true
}

// readDirFallback enumerates a directory with readdir + lstat for file
// systems where getattrlistbulk does not work.
func readDirFallback(dir string, fn func(Entry) bool) error {
	items, err := os.ReadDir(dir)
	if err != nil {
		return err
	}
	for _, item := range items {
		info, err := item.Info() // lstat: does not follow symlinks
		if err != nil {
			continue // the entry vanished between readdir and lstat
		}
		if !fn(entryFromInfo(item.Name(), info)) {
			return nil
		}
	}
	return nil
}

func entryFromInfo(name string, info os.FileInfo) Entry {
	entry := Entry{
		Name:    name,
		Kind:    kindFromMode(info.Mode()),
		Size:    info.Size(),
		ModTime: info.ModTime().Unix(),
	}
	if stat, ok := info.Sys().(*syscall.Stat_t); ok {
		entry.Dev = uint32(stat.Dev)
		entry.FileID = stat.Ino
		entry.NLink = uint32(stat.Nlink)
		entry.Alloc = stat.Blocks * 512
	}
	return entry
}

func kindFromVnode(objectType uint32) Kind {
	switch objectType {
	case vnodeRegular:
		return KindFile
	case vnodeDir:
		return KindDir
	case vnodeSymlink:
		return KindSymlink
	default:
		return KindOther
	}
}

func kindFromMode(mode fs.FileMode) Kind {
	switch {
	case mode&fs.ModeSymlink != 0:
		return KindSymlink
	case mode.IsDir():
		return KindDir
	case mode.IsRegular():
		return KindFile
	default:
		return KindOther
	}
}

func isUnsupported(err error) bool {
	return errors.Is(err, unix.ENOTSUP) || errors.Is(err, unix.EOPNOTSUPP) || errors.Is(err, unix.EINVAL)
}

// pathError wraps a syscall error so that errors.Is works with fs.ErrPermission
// and fs.ErrNotExist. unix.Errno has no Is method; syscall.Errno does.
func pathError(op, path string, err error) error {
	var errno unix.Errno
	if errors.As(err, &errno) {
		err = syscall.Errno(errno)
	}
	return &os.PathError{Op: op, Path: filepath.Clean(path), Err: err}
}
