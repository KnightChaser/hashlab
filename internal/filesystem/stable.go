package filesystem

import (
	"fmt"
	"os"
)

// CheckStable is a best-effort detector of modification during a read. It
// compares handle metadata captured at open with metadata after the read,
// requires the byte count to equal the final size, and checks that the path
// still names the same file. It is not snapshot isolation: a writer that
// restores size and timestamps can evade it.
func CheckStable(f *os.File, path string, before FileMeta, bytesRead int64) error {
	after, err := HandleMeta(f)
	if err != nil {
		return fmt.Errorf("%w: cannot re-read metadata: %v", ErrChanged, err)
	}
	if !before.SameContentState(after) {
		return fmt.Errorf("%w: size or timestamps changed", ErrChanged)
	}
	if after.Size != bytesRead {
		return fmt.Errorf("%w: read %d bytes but file size is %d", ErrChanged, bytesRead, after.Size)
	}
	pm, err := PathMeta(path)
	if err != nil {
		return fmt.Errorf("%w: path no longer resolves to the file", ErrChanged)
	}
	if before.HasID && pm.HasID && pm.ID != before.ID {
		return fmt.Errorf("%w: path now refers to a different file", ErrChanged)
	}
	return nil
}
