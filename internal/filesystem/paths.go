// Package filesystem implements safe, read-only file access for HashLab:
// opening regular files without following reparse points, file stability
// checks, root containment and deterministic directory enumeration.
package filesystem

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"time"
)

// Errors reported for rejected paths and files.
var (
	ErrNotRegular   = errors.New("not a regular file")
	ErrReparsePoint = errors.New("symbolic link, junction or other reparse point (not followed)")
	ErrDevicePath   = errors.New("device or special path is not allowed")
	ErrOutsideRoot  = errors.New("path resolves outside the selected root")
	ErrChanged      = errors.New("file changed while it was being read")
)

// FileID identifies a file on a volume (volume serial + file index on Windows).
type FileID struct {
	Volume uint64
	Index  uint64
}

// FileMeta is metadata captured from an open handle.
type FileMeta struct {
	Size       int64
	ModTime    time.Time
	ChangeTime time.Time // zero when unavailable
	ID         FileID
	HasID      bool
	Attributes uint32
}

// SameContentState reports whether two metadata snapshots describe the same
// file in the same observable state (identity, size and timestamps).
func (m FileMeta) SameContentState(o FileMeta) bool {
	if m.HasID && o.HasID && m.ID != o.ID {
		return false
	}
	return m.Size == o.Size && m.ModTime.Equal(o.ModTime) && m.ChangeTime.Equal(o.ChangeTime)
}

var reservedNames = map[string]bool{
	"CON": true, "PRN": true, "AUX": true, "NUL": true, "CONIN$": true, "CONOUT$": true,
	"COM0": true, "COM1": true, "COM2": true, "COM3": true, "COM4": true, "COM5": true, "COM6": true, "COM7": true, "COM8": true, "COM9": true,
	"COM¹": true, "COM²": true, "COM³": true,
	"LPT0": true, "LPT1": true, "LPT2": true, "LPT3": true, "LPT4": true, "LPT5": true, "LPT6": true, "LPT7": true, "LPT8": true, "LPT9": true,
	"LPT¹": true, "LPT²": true, "LPT³": true,
}

// IsReservedName reports whether a single path component is a Windows
// reserved device name, with or without an extension.
func IsReservedName(component string) bool {
	base := component
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	base = strings.TrimRight(base, " ")
	return reservedNames[strings.ToUpper(base)]
}

// CheckLocalPath validates an absolute path supplied by a native dialog or
// file drop before it is opened. It rejects device namespaces, alternate data
// streams and reserved device names.
func CheckLocalPath(p string) (string, error) {
	if p == "" {
		return "", errors.New("empty path")
	}
	if strings.ContainsRune(p, 0) {
		return "", ErrDevicePath
	}
	if strings.HasPrefix(p, `\\.\`) || strings.HasPrefix(p, `\\?\`) || strings.HasPrefix(p, `//./`) || strings.HasPrefix(p, `//?/`) || strings.HasPrefix(p, `\??\`) {
		return "", ErrDevicePath
	}
	if !filepath.IsAbs(p) {
		return "", fmt.Errorf("path is not absolute")
	}
	clean := filepath.Clean(p)
	vol := filepath.VolumeName(clean)
	rest := clean[len(vol):]
	if strings.Contains(rest, ":") {
		return "", fmt.Errorf("alternate data streams are not supported")
	}
	for _, c := range strings.FieldsFunc(rest, func(r rune) bool { return r == '\\' || r == '/' }) {
		if IsReservedName(c) {
			return "", ErrDevicePath
		}
	}
	return clean, nil
}

// FoldKey returns a case-folded key for comparing Windows paths. NTFS uses a
// per-volume upcase table; simple Unicode lowercasing is an approximation.
func FoldKey(p string) string { return strings.ToLower(p) }

// RelJoin joins root and a slash-separated relative path.
func RelJoin(root, rel string) string {
	return filepath.Join(root, filepath.FromSlash(rel))
}
