package hashing

import (
	"context"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"hash"
	"io"
	"strings"
)

// DefaultBufferSize is the per-reader buffer used by HashReader (1 MiB).
const DefaultBufferSize = 1 << 20

// Digest is a finalized digest value.
type Digest struct {
	AlgorithmID string
	Sum         []byte
}

// Hex returns the canonical lowercase hexadecimal encoding.
func (d Digest) Hex() string { return hex.EncodeToString(d.Sum) }

// Base64 returns RFC 4648 standard padded Base64.
func (d Digest) Base64() string { return base64.StdEncoding.EncodeToString(d.Sum) }

// HashReader hashes r with every algorithm in ids during one sequential read.
// See HashReaderAlgs for semantics.
func HashReader(ctx context.Context, r io.Reader, ids []string, progress func(bytesRead int64)) ([]Digest, error) {
	algs, err := Resolve(ids)
	if err != nil {
		return nil, err
	}
	digests, _, err := HashReaderAlgs(ctx, r, algs, nil, progress)
	return digests, err
}

// HashReaderAlgs streams r once through a fresh hasher per algorithm. buf may
// be nil (a DefaultBufferSize buffer is allocated) or a caller-owned buffer
// that is reused across calls by one goroutine. progress, when non-nil,
// receives the cumulative number of physical bytes read after every chunk.
//
// Data returned together with an error by Read is hashed, following the
// io.Reader contract, but no digest is returned for any error other than
// io.EOF. The context is checked before every read.
func HashReaderAlgs(ctx context.Context, r io.Reader, algs []Algorithm, buf []byte, progress func(int64)) ([]Digest, int64, error) {
	if len(algs) == 0 {
		return nil, 0, errors.New("no algorithm selected")
	}
	if len(buf) == 0 {
		buf = make([]byte, DefaultBufferSize)
	}
	hashers := make([]hash.Hash, len(algs))
	for i, a := range algs {
		hashers[i] = a.New()
	}
	var total int64
	for {
		if err := ctx.Err(); err != nil {
			return nil, total, err
		}
		n, rerr := r.Read(buf)
		if n < 0 || n > len(buf) {
			return nil, total, fmt.Errorf("reader returned invalid count %d", n)
		}
		if n > 0 {
			chunk := buf[:n]
			for _, h := range hashers {
				// hash.Hash.Write never returns an error.
				h.Write(chunk)
			}
			total += int64(n)
			if progress != nil {
				progress(total)
			}
		}
		if rerr == io.EOF {
			break
		}
		if rerr != nil {
			return nil, total, rerr
		}
	}
	if err := ctx.Err(); err != nil {
		return nil, total, err
	}
	out := make([]Digest, len(algs))
	for i, a := range algs {
		out[i] = Digest{AlgorithmID: a.ID, Sum: hashers[i].Sum(nil)}
	}
	return out, total, nil
}

// HashBytes hashes an in-memory byte slice with each algorithm.
func HashBytes(data []byte, algs []Algorithm) []Digest {
	out := make([]Digest, len(algs))
	for i, a := range algs {
		h := a.New()
		h.Write(data)
		out[i] = Digest{AlgorithmID: a.ID, Sum: h.Sum(nil)}
	}
	return out
}

// Sum hashes data with a single algorithm.
func Sum(a Algorithm, data []byte) []byte {
	h := a.New()
	h.Write(data)
	return h.Sum(nil)
}

// ParseExpected decodes an expected digest given as hexadecimal (either
// case, optional surrounding whitespace) or standard padded Base64, and
// requires the exact digest length of the algorithm.
func ParseExpected(a Algorithm, s string) ([]byte, string, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil, "", errors.New("expected digest is empty")
	}
	if len(s) == a.DigestBytes*2 && isHex(s) {
		b, err := hex.DecodeString(s)
		if err != nil {
			return nil, "", err
		}
		return b, "hex", nil
	}
	if isHex(s) {
		return nil, "", fmt.Errorf("hex digest has %d characters; %s requires %d", len(s), a.Name, a.DigestBytes*2)
	}
	b, err := base64.StdEncoding.Strict().DecodeString(s)
	if err != nil {
		return nil, "", fmt.Errorf("not a valid hex or standard padded Base64 digest")
	}
	if len(b) != a.DigestBytes {
		return nil, "", fmt.Errorf("Base64 digest decodes to %d bytes; %s requires %d", len(b), a.Name, a.DigestBytes)
	}
	return b, "base64", nil
}

// Equal compares two digests in constant time with respect to content.
func Equal(a, b []byte) bool {
	return len(a) == len(b) && subtle.ConstantTimeCompare(a, b) == 1
}

func isHex(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F') {
			return false
		}
	}
	return len(s) > 0
}

// CandidatesForHexLength returns algorithms whose digest length matches a hex
// string of n characters. Length alone never identifies an algorithm.
func CandidatesForHexLength(n int) []Algorithm {
	var out []Algorithm
	for _, a := range registry {
		if a.DigestBytes*2 == n {
			out = append(out, a)
		}
	}
	return out
}
