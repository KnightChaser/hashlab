// Package integrity orchestrates file hashing, manifest generation and
// verification jobs on top of the hashing, filesystem and manifest packages.
package integrity

import (
	"context"
	"errors"
	"io"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
)

// Row statuses for file hashing.
const (
	StQueued    = "queued"
	StHashing   = "hashing"
	StOK        = "ok"
	StChanged   = "changed"
	StFailed    = "failed"
	StCancelled = "cancelled"
)

// DigestDTOs converts digests for the bridge.
func DigestDTOs(ds []hashing.Digest) []dto.Digest {
	out := make([]dto.Digest, len(ds))
	for i, d := range ds {
		a, _ := hashing.Lookup(d.AlgorithmID)
		out[i] = dto.Digest{AlgorithmID: d.AlgorithmID, Name: a.Name, Bits: a.DigestBits(), Hex: d.Hex(), Base64: d.Base64()}
	}
	return out
}

// AlgorithmDTO converts a registry entry.
func AlgorithmDTO(a hashing.Algorithm) dto.Algorithm {
	return dto.Algorithm{ID: a.ID, Name: a.Name, DigestBits: a.DigestBits(), DigestBytes: a.DigestBytes, Family: a.Family, Legacy: a.Legacy, Note: a.Note, Library: a.Library}
}

// FileOutcome is the result of hashing one open file.
type FileOutcome struct {
	Status  string
	Digests []hashing.Digest
	Bytes   int64
	Err     error
	Elapsed time.Duration
}

// countingReader reports deltas to a progress callback without per-chunk events.
type progressReader struct {
	r     io.Reader
	delta func(int64)
}

func (p *progressReader) Read(b []byte) (int, error) {
	n, err := p.r.Read(b)
	if n > 0 && p.delta != nil {
		p.delta(int64(n))
	}
	return n, err
}

// HashOpenFile streams an already opened, validated file through all
// algorithms and performs the stability check. The file is closed.
func HashOpenFile(ctx context.Context, f *os.File, meta filesystem.FileMeta, path string, algs []hashing.Algorithm, buf []byte, delta func(int64)) FileOutcome {
	defer f.Close()
	start := time.Now()
	digests, n, err := hashing.HashReaderAlgs(ctx, &progressReader{r: f, delta: delta}, algs, buf, nil)
	out := FileOutcome{Bytes: n, Elapsed: time.Since(start)}
	switch {
	case ctx.Err() != nil:
		out.Status, out.Err = StCancelled, ctx.Err()
	case err != nil:
		out.Status, out.Err = StFailed, sanitizeErr(err)
	default:
		if serr := filesystem.CheckStable(f, path, meta, n); serr != nil {
			out.Status, out.Err = StChanged, serr
		} else {
			out.Status, out.Digests = StOK, digests
		}
	}
	return out
}

// sanitizeErr strips absolute paths from *PathError so messages stay short.
func sanitizeErr(err error) error {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return errors.New(pe.Op + ": " + pe.Err.Error())
	}
	return err
}

// ErrText returns a display string for err.
func ErrText(err error) string {
	if err == nil {
		return ""
	}
	return sanitizeErr(err).Error()
}

func i64(n int64) string { return strconv.FormatInt(n, 10) }

func containsFold(hay, needle string) bool {
	return strings.Contains(strings.ToLower(hay), strings.ToLower(needle))
}

// ClampWorkers bounds file worker counts to 1..8 (default 2).
func ClampWorkers(n int) int {
	if n <= 0 {
		return 2
	}
	if n > 8 {
		return 8
	}
	return n
}
