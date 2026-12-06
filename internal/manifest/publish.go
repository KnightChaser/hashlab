package manifest

import (
	"bufio"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"

	"github.com/KnightChaser/hashlab/internal/filesystem"
)

// ErrExists is returned when the destination exists and overwrite was not approved.
var ErrExists = errors.New("destination already exists")

// TempPath returns a unique same-directory temporary name for dest.
func TempPath(dest string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(dest), filesystem.TempPrefix+hex.EncodeToString(b[:])+".tmp"), nil
}

// WriteAtomic writes dest by streaming into a same-directory temporary file,
// flushing and closing it, then renaming it into place. Without overwrite
// the rename fails if dest exists (no clobber). With overwrite an existing
// regular file is replaced atomically by MoveFileEx; directories and reparse
// points are never replaced. The temporary file is removed on any failure.
func WriteAtomic(dest string, overwrite bool, write func(w io.Writer) error) (err error) {
	if pm, statErr := filesystem.PathMeta(dest); statErr == nil {
		if !overwrite {
			return ErrExists
		}
		if pm.Attributes&(filesystem.AttrDir|filesystem.AttrReparse|filesystem.AttrDevice) != 0 {
			return fmt.Errorf("destination is a directory, link or device and will not be replaced")
		}
	}
	tmp, err := TempPath(dest)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return fmt.Errorf("create temporary file: %w", err)
	}
	committed := false
	defer func() {
		if !committed {
			f.Close()
			os.Remove(tmp)
		}
	}()
	bw := bufio.NewWriterSize(f, 1<<16)
	if err := write(bw); err != nil {
		return err
	}
	if err := bw.Flush(); err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	from, _ := windows.UTF16PtrFromString(tmp)
	to, _ := windows.UTF16PtrFromString(dest)
	var flags uint32 = windows.MOVEFILE_WRITE_THROUGH
	if overwrite {
		flags |= windows.MOVEFILE_REPLACE_EXISTING
	}
	if err := windows.MoveFileEx(from, to, flags); err != nil {
		os.Remove(tmp)
		committed = true // file already closed and removed
		if errors.Is(err, windows.ERROR_ALREADY_EXISTS) || errors.Is(err, windows.ERROR_FILE_EXISTS) {
			return ErrExists
		}
		return fmt.Errorf("publish: %w", err)
	}
	committed = true
	return nil
}
