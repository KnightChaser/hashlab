// Package hashing provides the algorithm registry and the streaming
// multi-algorithm hash engine used by every HashLab workspace.
//
// All primitives come from the Go standard library, golang.org/x/crypto and
// github.com/zeebo/blake3. No primitive is implemented here.
package hashing

import (
	"crypto/md5"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/sha3"
	"crypto/sha512"
	"fmt"
	"hash"

	"github.com/zeebo/blake3"
	"golang.org/x/crypto/blake2b"
	"golang.org/x/crypto/blake2s"
)

// Algorithm describes one registry entry.
type Algorithm struct {
	ID          string
	Name        string
	DigestBytes int
	Family      string
	Legacy      bool
	Note        string
	Library     string
	// New returns a fresh, independent hash instance.
	New func() hash.Hash
}

// DigestBits returns the digest length in bits.
func (a Algorithm) DigestBits() int { return a.DigestBytes * 8 }

// mustUnkeyed wraps BLAKE2 constructors, which only fail for an invalid key.
// The key is always nil here, so an error is a programming fault.
func mustUnkeyed(f func([]byte) (hash.Hash, error)) func() hash.Hash {
	return func() hash.Hash {
		h, err := f(nil)
		if err != nil {
			panic(fmt.Sprintf("hashing: unkeyed BLAKE2 constructor failed: %v", err))
		}
		return h
	}
}

var registry = []Algorithm{
	{ID: "md5", Name: "MD5", DigestBytes: 16, Family: "Legacy", Legacy: true, Note: "Legacy; not collision-resistant", Library: "crypto/md5", New: md5.New},
	{ID: "sha1", Name: "SHA-1", DigestBytes: 20, Family: "Legacy", Legacy: true, Note: "Legacy; not collision-resistant", Library: "crypto/sha1", New: sha1.New},
	{ID: "sha224", Name: "SHA-224", DigestBytes: 28, Family: "SHA-2", Note: "SHA-2", Library: "crypto/sha256", New: sha256.New224},
	{ID: "sha256", Name: "SHA-256", DigestBytes: 32, Family: "SHA-2", Note: "SHA-2; default", Library: "crypto/sha256", New: sha256.New},
	{ID: "sha384", Name: "SHA-384", DigestBytes: 48, Family: "SHA-2", Note: "SHA-2", Library: "crypto/sha512", New: sha512.New384},
	{ID: "sha512", Name: "SHA-512", DigestBytes: 64, Family: "SHA-2", Note: "SHA-2; default", Library: "crypto/sha512", New: sha512.New},
	{ID: "sha512-224", Name: "SHA-512/224", DigestBytes: 28, Family: "SHA-2", Note: "SHA-2 variant with distinct IV; not truncated SHA-512", Library: "crypto/sha512", New: sha512.New512_224},
	{ID: "sha512-256", Name: "SHA-512/256", DigestBytes: 32, Family: "SHA-2", Note: "SHA-2 variant with distinct IV; not truncated SHA-512", Library: "crypto/sha512", New: sha512.New512_256},
	{ID: "sha3-224", Name: "SHA3-224", DigestBytes: 28, Family: "SHA-3", Note: "FIPS 202; not Keccak-224", Library: "crypto/sha3", New: func() hash.Hash { return sha3.New224() }},
	{ID: "sha3-256", Name: "SHA3-256", DigestBytes: 32, Family: "SHA-3", Note: "FIPS 202; not Keccak-256", Library: "crypto/sha3", New: func() hash.Hash { return sha3.New256() }},
	{ID: "sha3-384", Name: "SHA3-384", DigestBytes: 48, Family: "SHA-3", Note: "FIPS 202", Library: "crypto/sha3", New: func() hash.Hash { return sha3.New384() }},
	{ID: "sha3-512", Name: "SHA3-512", DigestBytes: 64, Family: "SHA-3", Note: "FIPS 202", Library: "crypto/sha3", New: func() hash.Hash { return sha3.New512() }},
	{ID: "blake2b-256", Name: "BLAKE2b-256", DigestBytes: 32, Family: "BLAKE", Note: "Unkeyed; not truncated BLAKE2b-512", Library: "golang.org/x/crypto/blake2b", New: mustUnkeyed(blake2b.New256)},
	{ID: "blake2b-512", Name: "BLAKE2b-512", DigestBytes: 64, Family: "BLAKE", Note: "Unkeyed", Library: "golang.org/x/crypto/blake2b", New: mustUnkeyed(blake2b.New512)},
	{ID: "blake2s-256", Name: "BLAKE2s-256", DigestBytes: 32, Family: "BLAKE", Note: "Unkeyed", Library: "golang.org/x/crypto/blake2s", New: mustUnkeyed(blake2s.New256)},
	{ID: "blake3-256", Name: "BLAKE3", DigestBytes: 32, Family: "BLAKE", Note: "Fixed 32-byte output; unkeyed", Library: "github.com/zeebo/blake3", New: func() hash.Hash { return blake3.New() }},
}

var byID = func() map[string]Algorithm {
	m := make(map[string]Algorithm, len(registry))
	for _, a := range registry {
		m[a.ID] = a
	}
	return m
}()

// DefaultIDs is the initial selection (SHA-256 and SHA-512).
var DefaultIDs = []string{"sha256", "sha512"}

// All returns a copy of the registry in display order.
func All() []Algorithm {
	out := make([]Algorithm, len(registry))
	copy(out, registry)
	return out
}

// Lookup returns the algorithm for id.
func Lookup(id string) (Algorithm, bool) {
	a, ok := byID[id]
	return a, ok
}

// Resolve deduplicates ids (keeping first occurrence order), rejects unknown
// IDs and rejects an empty selection.
func Resolve(ids []string) ([]Algorithm, error) {
	if len(ids) == 0 {
		return nil, fmt.Errorf("no algorithm selected")
	}
	seen := make(map[string]bool, len(ids))
	out := make([]Algorithm, 0, len(ids))
	for _, id := range ids {
		if seen[id] {
			continue
		}
		a, ok := byID[id]
		if !ok {
			return nil, fmt.Errorf("unknown algorithm %q", id)
		}
		seen[id] = true
		out = append(out, a)
	}
	return out, nil
}
