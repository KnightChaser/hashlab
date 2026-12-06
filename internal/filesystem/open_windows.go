//go:build windows

package filesystem

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

// longPath converts an absolute path to the extended-length form so paths
// longer than MAX_PATH can be opened.
func longPath(p string) string {
	if strings.HasPrefix(p, `\\?\`) {
		return p
	}
	if strings.HasPrefix(p, `\\`) {
		return `\\?\UNC\` + p[2:]
	}
	return `\\?\` + p
}

// Win32 definitions not exported by golang.org/x/sys/windows.
const (
	fileNameNormalized = 0x0 // FILE_NAME_NORMALIZED
	volumeNameDOS      = 0x0 // VOLUME_NAME_DOS
)

// fileBasicInfo mirrors FILE_BASIC_INFO (four LARGE_INTEGERs + DWORD, 8-byte aligned).
type fileBasicInfo struct {
	CreationTime   int64
	LastAccessTime int64
	LastWriteTime  int64
	ChangeTime     int64
	FileAttributes uint32
	_              uint32
}

func filetime(ft windows.Filetime) time.Time { return time.Unix(0, ft.Nanoseconds()) }

// OpenRegular opens path read-only. A final reparse point (symbolic link,
// junction, cloud placeholder, etc.) is opened as itself and rejected rather
// than followed. Non-disk handles (devices, pipes) and directories are
// rejected. The returned metadata comes from the open handle.
func OpenRegular(path string) (*os.File, FileMeta, error) {
	clean, err := CheckLocalPath(path)
	if err != nil {
		return nil, FileMeta{}, err
	}
	p16, err := windows.UTF16PtrFromString(longPath(clean))
	if err != nil {
		return nil, FileMeta{}, ErrDevicePath
	}
	h, err := windows.CreateFile(p16, windows.GENERIC_READ,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_SEQUENTIAL_SCAN|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, FileMeta{}, describeOpenError(err)
	}
	ok := false
	defer func() {
		if !ok {
			windows.CloseHandle(h)
		}
	}()
	ft, err := windows.GetFileType(h)
	if err != nil {
		return nil, FileMeta{}, err
	}
	if ft != windows.FILE_TYPE_DISK {
		return nil, FileMeta{}, ErrDevicePath
	}
	meta, err := handleMeta(h)
	if err != nil {
		return nil, FileMeta{}, err
	}
	if meta.Attributes&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
		return nil, FileMeta{}, ErrReparsePoint
	}
	if meta.Attributes&windows.FILE_ATTRIBUTE_DIRECTORY != 0 {
		return nil, FileMeta{}, fmt.Errorf("%w: is a directory", ErrNotRegular)
	}
	if meta.Attributes&windows.FILE_ATTRIBUTE_DEVICE != 0 {
		return nil, FileMeta{}, ErrDevicePath
	}
	ok = true
	return os.NewFile(uintptr(h), clean), meta, nil
}

func handleMeta(h windows.Handle) (FileMeta, error) {
	var bhi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &bhi); err != nil {
		return FileMeta{}, err
	}
	m := FileMeta{
		Size:       int64(bhi.FileSizeHigh)<<32 | int64(bhi.FileSizeLow),
		ModTime:    filetime(bhi.LastWriteTime),
		ID:         FileID{Volume: uint64(bhi.VolumeSerialNumber), Index: uint64(bhi.FileIndexHigh)<<32 | uint64(bhi.FileIndexLow)},
		HasID:      true,
		Attributes: bhi.FileAttributes,
	}
	var basic fileBasicInfo
	if err := windows.GetFileInformationByHandleEx(h, windows.FileBasicInfo, (*byte)(unsafe.Pointer(&basic)), uint32(unsafe.Sizeof(basic))); err == nil {
		m.ChangeTime = time.Unix(0, (basic.ChangeTime-116444736000000000)*100)
	}
	return m, nil
}

// HandleMeta re-reads metadata from an open file.
func HandleMeta(f *os.File) (FileMeta, error) {
	return handleMeta(windows.Handle(f.Fd()))
}

// FinalPath returns the normalized final path of an open handle.
func FinalPath(f *os.File) (string, error) {
	return finalPathOf(windows.Handle(f.Fd()))
}

func finalPathOf(h windows.Handle) (string, error) {
	buf := make([]uint16, 512)
	for {
		n, err := windows.GetFinalPathNameByHandle(h, &buf[0], uint32(len(buf)), fileNameNormalized|volumeNameDOS)
		if err != nil {
			return "", err
		}
		if int(n) < len(buf) {
			return stripExtended(windows.UTF16ToString(buf[:n])), nil
		}
		buf = make([]uint16, n+1)
	}
}

func stripExtended(p string) string {
	if strings.HasPrefix(p, `\\?\UNC\`) {
		return `\\` + p[8:]
	}
	return strings.TrimPrefix(p, `\\?\`)
}

// ResolveRoot opens a directory selected by the user and returns its final
// (link-resolved) path. The selected root itself may be reached through a
// link the user chose; nothing below it is followed.
func ResolveRoot(dir string) (string, error) {
	clean, err := CheckLocalPath(dir)
	if err != nil {
		return "", err
	}
	p16, err := windows.UTF16PtrFromString(longPath(clean))
	if err != nil {
		return "", ErrDevicePath
	}
	h, err := windows.CreateFile(p16, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return "", describeOpenError(err)
	}
	defer windows.CloseHandle(h)
	var bhi windows.ByHandleFileInformation
	if err := windows.GetFileInformationByHandle(h, &bhi); err != nil {
		return "", err
	}
	if bhi.FileAttributes&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
		return "", errors.New("selected root is not a directory")
	}
	return finalPathOf(h)
}

// IsWithin reports whether final path p lies strictly inside final root.
func IsWithin(root, p string) bool {
	r := strings.TrimRight(FoldKey(filepath.Clean(root)), `\`) + `\`
	return strings.HasPrefix(FoldKey(filepath.Clean(p)), r)
}

// OpenWithinRoot opens rel (slash-separated) below root and verifies through
// the handle's final path that the opened file is inside finalRoot. Every
// intermediate directory is checked for reparse points before opening.
func OpenWithinRoot(root, finalRoot, rel string) (*os.File, FileMeta, error) {
	parts := strings.Split(rel, "/")
	cur := root
	for _, part := range parts[:len(parts)-1] {
		cur = filepath.Join(cur, part)
		attrs, err := pathAttributes(cur)
		if err != nil {
			return nil, FileMeta{}, err
		}
		if attrs&windows.FILE_ATTRIBUTE_REPARSE_POINT != 0 {
			return nil, FileMeta{}, ErrReparsePoint
		}
		if attrs&windows.FILE_ATTRIBUTE_DIRECTORY == 0 {
			return nil, FileMeta{}, os.ErrNotExist
		}
	}
	full := RelJoin(root, rel)
	f, meta, err := OpenRegular(full)
	if err != nil {
		return nil, FileMeta{}, err
	}
	fp, err := FinalPath(f)
	if err != nil || !IsWithin(finalRoot, fp) {
		f.Close()
		if err != nil {
			return nil, FileMeta{}, err
		}
		return nil, FileMeta{}, ErrOutsideRoot
	}
	return f, meta, nil
}

func pathAttributes(p string) (uint32, error) {
	p16, err := windows.UTF16PtrFromString(longPath(p))
	if err != nil {
		return 0, ErrDevicePath
	}
	a, err := windows.GetFileAttributes(p16)
	if err != nil {
		return 0, describeOpenError(err)
	}
	return a, nil
}

// PathMeta returns metadata of path without following a final reparse point.
func PathMeta(path string) (FileMeta, error) {
	clean, err := CheckLocalPath(path)
	if err != nil {
		return FileMeta{}, err
	}
	p16, _ := windows.UTF16PtrFromString(longPath(clean))
	h, err := windows.CreateFile(p16, 0, windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_OPEN_REPARSE_POINT|windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return FileMeta{}, describeOpenError(err)
	}
	defer windows.CloseHandle(h)
	return handleMeta(h)
}

// AttrHidden etc. expose attribute bits for scan filters.
const (
	AttrHidden  = windows.FILE_ATTRIBUTE_HIDDEN
	AttrSystem  = windows.FILE_ATTRIBUTE_SYSTEM
	AttrReparse = windows.FILE_ATTRIBUTE_REPARSE_POINT
	AttrDir     = windows.FILE_ATTRIBUTE_DIRECTORY
	AttrDevice  = windows.FILE_ATTRIBUTE_DEVICE
)

func describeOpenError(err error) error {
	switch {
	case errors.Is(err, windows.ERROR_SHARING_VIOLATION):
		return fmt.Errorf("file is locked by another process (sharing violation)")
	case errors.Is(err, windows.ERROR_LOCK_VIOLATION):
		return fmt.Errorf("file region is locked by another process")
	case errors.Is(err, windows.ERROR_ACCESS_DENIED):
		return fmt.Errorf("access denied")
	case errors.Is(err, windows.ERROR_FILE_NOT_FOUND), errors.Is(err, windows.ERROR_PATH_NOT_FOUND):
		return fmt.Errorf("%w: file not found", os.ErrNotExist)
	case errors.Is(err, windows.ERROR_NOT_READY), errors.Is(err, windows.ERROR_DEV_NOT_EXIST), errors.Is(err, windows.ERROR_BAD_NETPATH):
		return fmt.Errorf("drive or network location is not available")
	case errors.Is(err, windows.ERROR_CANT_ACCESS_FILE):
		return fmt.Errorf("the file cannot be accessed by the system (possibly an unsupported reparse point)")
	}
	return err
}

// entryAttributes extracts Win32 attributes from a directory entry FileInfo.
func entryAttributes(fi os.FileInfo) uint32 {
	if d, ok := fi.Sys().(*syscall.Win32FileAttributeData); ok {
		return d.FileAttributes
	}
	return 0
}
