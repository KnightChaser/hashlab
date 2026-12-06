package manifest

import (
	"sort"
	"strings"

	"github.com/KnightChaser/hashlab/internal/hashing"
)

// PartialSuffix is appended to explicitly exported partial manifests.
const PartialSuffix = ".partial"

// ConsolidatedName returns the consolidated manifest file name, e.g.
// "SHA256SUMS.sha256" or "SHA3-256SUMS.sha3-256".
func ConsolidatedName(a hashing.Algorithm) string {
	return strings.ToUpper(a.ID) + "SUMS." + a.ID
}

// SidecarName appends the algorithm suffix to the complete file name.
func SidecarName(base string, a hashing.Algorithm) string { return base + "." + a.ID }

var gnuNames = map[string][]string{
	"md5sums": {"md5"}, "sha1sums": {"sha1"}, "sha224sums": {"sha224"}, "sha256sums": {"sha256"},
	"sha384sums": {"sha384"}, "sha512sums": {"sha512"}, "b2sums": {"blake2b-512", "blake2b-256"},
}

// ChecksumSuffixes returns lowercase suffixes of recognised checksum files.
func ChecksumSuffixes() []string {
	var out []string
	for _, a := range hashing.All() {
		out = append(out, "."+a.ID)
	}
	return append(out, ".md5sum", ".sha1sum", ".sha256sum", ".sha512sum")
}

// ChecksumNames returns lowercase aggregate manifest names without suffix.
func ChecksumNames() []string {
	var out []string
	for n := range gnuNames {
		out = append(out, n)
	}
	for _, a := range hashing.All() {
		out = append(out, strings.ToLower(a.ID)+"sums")
	}
	sort.Strings(out)
	return out
}

// Detect returns the algorithm(s) implied by a manifest or sidecar file
// name. Exactly one candidate means the name is unambiguous; zero means the
// user must choose. Digest length alone is never used here.
func Detect(fileName string) []hashing.Algorithm {
	n := strings.ToLower(fileName)
	n = strings.TrimSuffix(n, PartialSuffix)
	var ids []string
	best := ""
	for _, a := range hashing.All() {
		if strings.HasSuffix(n, "."+a.ID) && len(a.ID) > len(best) {
			best = a.ID
		}
	}
	if best != "" {
		ids = []string{best}
	} else {
		for _, alias := range []struct{ s, id string }{{".md5sum", "md5"}, {".sha1sum", "sha1"}, {".sha256sum", "sha256"}, {".sha512sum", "sha512"}} {
			if strings.HasSuffix(n, alias.s) {
				ids = []string{alias.id}
			}
		}
	}
	if ids == nil {
		if c, ok := gnuNames[n]; ok {
			ids = c
		}
		for _, a := range hashing.All() {
			if n == strings.ToLower(a.ID)+"sums" {
				ids = []string{a.ID}
			}
		}
	}
	var out []hashing.Algorithm
	for _, id := range ids {
		if a, ok := hashing.Lookup(id); ok {
			out = append(out, a)
		}
	}
	return out
}
