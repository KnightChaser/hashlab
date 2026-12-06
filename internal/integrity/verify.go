package integrity

import (
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
	"github.com/KnightChaser/hashlab/internal/jobs"
	"github.com/KnightChaser/hashlab/internal/manifest"
)

// Verification result categories.
const (
	VMatch     = "MATCH"
	VMismatch  = "MISMATCH"
	VMissing   = "MISSING"
	VUnread    = "UNREADABLE"
	VChanged   = "CHANGED_DURING_READ"
	VInvalid   = "INVALID_ENTRY"
	VSkipped   = "SKIPPED"
	VCancelled = "CANCELLED"
	VExtra     = "EXTRA"
)

// VerifyJob holds verification rows.
type VerifyJob struct {
	mu     sync.Mutex
	rows   []dto.VerifyRow
	Result dto.VerifyResult
}

// Rows returns a copy of rows.
func (v *VerifyJob) Rows() []dto.VerifyRow {
	v.mu.Lock()
	defer v.mu.Unlock()
	return append([]dto.VerifyRow(nil), v.rows...)
}

func (v *VerifyJob) add(r dto.VerifyRow) {
	v.mu.Lock()
	r.Index = len(v.rows)
	v.rows = append(v.rows, r)
	v.mu.Unlock()
}

func (v *VerifyJob) page(off, lim int, filter string) ([]any, int) {
	v.mu.Lock()
	defer v.mu.Unlock()
	var sel []int
	for i, r := range v.rows {
		if filter == "" || r.Status == filter || containsFold(r.Path, filter) || containsFold(r.Detail, filter) {
			sel = append(sel, i)
		}
	}
	out := []any{}
	for k := off; k < len(sel) && k < off+lim; k++ {
		out = append(out, v.rows[sel[k]])
	}
	return out, len(sel)
}

// InspectManifest reads a manifest's name and first line to suggest
// algorithms. Name-based detection is authoritative; length-based
// candidates are only suggestions and always require explicit choice.
func InspectManifest(path string) dto.ManifestInfo {
	info := dto.ManifestInfo{Path: path, Name: filepath.Base(path), Dir: filepath.Dir(path), Detected: []dto.Algorithm{}, Candidates: []dto.Algorithm{}}
	for _, a := range manifest.Detect(info.Name) {
		info.Detected = append(info.Detected, AlgorithmDTO(a))
	}
	f, meta, err := filesystem.OpenRegular(path)
	if err != nil {
		info.Error = ErrText(err)
		return info
	}
	defer f.Close()
	info.Size = i64(meta.Size)
	buf := make([]byte, 4096)
	n, _ := f.Read(buf)
	line := strings.TrimPrefix(string(buf[:n]), "\ufeff")
	line = strings.TrimPrefix(line, `\`)
	k := 0
	for k < len(line) && isHexByte(line[k]) {
		k++
	}
	info.FirstDigest = k
	for _, a := range hashing.CandidatesForHexLength(k) {
		info.Candidates = append(info.Candidates, AlgorithmDTO(a))
	}
	return info
}

func isHexByte(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

// StartVerifyFile checks one file against an expected digest.
func StartVerifyFile(m *jobs.Manager, path, algID, expected string) (*jobs.Job, error) {
	a, ok := hashing.Lookup(algID)
	if !ok {
		return nil, fmt.Errorf("choose an algorithm explicitly")
	}
	want, _, err := hashing.ParseExpected(a, expected)
	if err != nil {
		return nil, err
	}
	v := &VerifyJob{}
	return m.Start("verify", "Verify "+filepath.Base(path), true, func(ctx context.Context, j *jobs.Job) error {
		j.SetData(v)
		j.SetPager(v.page, func() int { v.mu.Lock(); defer v.mu.Unlock(); return len(v.rows) })
		j.Update(func(p *jobs.Progress) { p.Phase, p.FilesTotal = "hashing", 1 })
		row := dto.VerifyRow{Path: path, AlgorithmID: a.ID, Expected: hex.EncodeToString(want)}
		f, meta, err := filesystem.OpenRegular(path)
		if err != nil {
			row.Status, row.Detail = openStatus(err), ErrText(err)
		} else {
			j.Update(func(p *jobs.Progress) { p.BytesTotal = meta.Size })
			var read int64
			out := HashOpenFile(ctx, f, meta, path, []hashing.Algorithm{a}, nil, func(d int64) {
				read += d
				r := read
				j.Update(func(p *jobs.Progress) { p.BytesDone, p.AlgBytes = r, r })
			})
			applyOutcome(&row, out, 0, want)
		}
		v.add(row)
		v.finish(j, ctx)
		return nil
	})
}

func openStatus(err error) string {
	switch {
	case errors.Is(err, os.ErrNotExist):
		return VMissing
	case errors.Is(err, filesystem.ErrReparsePoint), errors.Is(err, filesystem.ErrNotRegular), errors.Is(err, filesystem.ErrDevicePath), errors.Is(err, filesystem.ErrOutsideRoot):
		return VSkipped
	}
	return VUnread
}

func applyOutcome(row *dto.VerifyRow, out FileOutcome, ai int, want []byte) {
	switch out.Status {
	case StOK:
		got := out.Digests[ai].Sum
		row.Actual = hex.EncodeToString(got)
		if hashing.Equal(got, want) {
			row.Status = VMatch
		} else {
			row.Status = VMismatch
		}
	case StChanged:
		row.Status, row.Detail = VChanged, ErrText(out.Err)
	case StCancelled:
		row.Status = VCancelled
	default:
		row.Status, row.Detail = VUnread, ErrText(out.Err)
	}
}

func (v *VerifyJob) finish(j *jobs.Job, ctx context.Context) {
	v.mu.Lock()
	counts := map[string]int{}
	entries := 0
	for _, r := range v.rows {
		counts[r.Status]++
		if r.Status != VExtra {
			entries++
		}
	}
	res := dto.VerifyResult{Counts: counts, Entries: entries, Warnings: v.Result.Warnings}
	if res.Warnings == nil {
		res.Warnings = []string{}
	}
	switch {
	case ctx.Err() != nil:
		res.Aggregate = "CANCELLED"
	case entries == 0:
		res.Aggregate = "EMPTY"
	case counts[VMatch] == entries:
		res.Aggregate = "PASS"
	default:
		res.Aggregate = "FAIL"
	}
	v.Result = res
	v.mu.Unlock()
	if res.Aggregate == "FAIL" {
		j.MarkErrors()
	}
	j.Update(func(p *jobs.Progress) {
		for k, n := range counts {
			p.Counters[k] = int64(n)
		}
	})
	j.SetResult(res)
}

type check struct {
	alg      hashing.Algorithm
	want     []byte
	manifest string
	line     int
}

type item struct {
	rel    string
	checks []check
}

// StartVerifyManifests verifies one or more manifests (or sidecars) against
// an explicitly selected root. Paths are resolved only below root; each
// file is read once for all algorithms that reference it.
func StartVerifyManifests(m *jobs.Manager, specs []dto.ManifestSpec, root string, reportExtra bool) (*jobs.Job, error) {
	if len(specs) == 0 {
		return nil, errors.New("no manifest selected")
	}
	type spec struct {
		path string
		alg  hashing.Algorithm
	}
	var ss []spec
	for _, s := range specs {
		a, ok := hashing.Lookup(s.Algorithm)
		if !ok {
			return nil, fmt.Errorf("%s: choose the algorithm explicitly", filepath.Base(s.Path))
		}
		ss = append(ss, spec{s.Path, a})
	}
	v := &VerifyJob{}
	return m.Start("verify", "Verify manifest(s) in "+filepath.Base(root), true, func(ctx context.Context, j *jobs.Job) error {
		j.SetData(v)
		j.SetPager(v.page, func() int { v.mu.Lock(); defer v.mu.Unlock(); return len(v.rows) })
		j.Update(func(p *jobs.Progress) { p.Phase = "parsing" })
		finalRoot, err := filesystem.ResolveRoot(root)
		if err != nil {
			return fmt.Errorf("root folder: %v", ErrText(err))
		}
		items := map[string]*item{}
		manifestKeys := map[string]bool{}
		var warnings []string
		for _, s := range ss {
			name := filepath.Base(s.path)
			if rel, err := filepath.Rel(root, s.path); err == nil && !strings.HasPrefix(rel, "..") {
				manifestKeys[filesystem.FoldKey(filepath.ToSlash(rel))] = true
			}
			f, _, err := filesystem.OpenRegular(s.path)
			if err != nil {
				return fmt.Errorf("%s: %v", name, ErrText(err))
			}
			parsed, err := manifest.Parse(f, s.alg)
			f.Close()
			if err != nil {
				return fmt.Errorf("%s: %v", name, ErrText(err))
			}
			for _, w := range parsed.Warnings {
				warnings = append(warnings, name+": "+w)
			}
			for _, is := range parsed.Issues {
				detail := is.Reason
				if is.Raw != "" {
					detail += " — " + is.Raw
				}
				v.add(dto.VerifyRow{Path: is.Path, AlgorithmID: s.alg.ID, Status: VInvalid, Detail: detail, Manifest: name, Line: is.LineNo})
			}
			for _, e := range parsed.Entries {
				k := filesystem.FoldKey(e.Path)
				it := items[k]
				if it == nil {
					it = &item{rel: e.Path}
					items[k] = it
				} else if it.rel != e.Path {
					v.add(dto.VerifyRow{Path: e.Path, AlgorithmID: s.alg.ID, Status: VInvalid, Detail: "case-insensitive path collision with " + it.rel, Manifest: name, Line: e.LineNo})
					continue
				}
				dup := false
				for _, c := range it.checks {
					if c.alg.ID == s.alg.ID {
						dup = true
						if !hashing.Equal(c.want, e.Digest) {
							v.add(dto.VerifyRow{Path: e.Path, AlgorithmID: s.alg.ID, Status: VInvalid, Detail: "conflicting digest across manifests", Manifest: name, Line: e.LineNo})
						}
					}
				}
				if !dup {
					it.checks = append(it.checks, check{alg: s.alg, want: e.Digest, manifest: name, line: e.LineNo})
				}
			}
		}
		v.mu.Lock()
		v.Result.Warnings = warnings
		v.mu.Unlock()
		list := make([]*item, 0, len(items))
		for _, it := range items {
			list = append(list, it)
		}
		sort.Slice(list, func(a, b int) bool { return list[a].rel < list[b].rel })
		j.Update(func(p *jobs.Progress) { p.Phase, p.FilesTotal = "verifying", int64(len(list)) })
		buf := make([]byte, hashing.DefaultBufferSize)
		var physical int64
		for idx, it := range list {
			if ctx.Err() != nil {
				for _, rest := range list[idx:] {
					for _, c := range rest.checks {
						v.add(dto.VerifyRow{Path: rest.rel, AlgorithmID: c.alg.ID, Status: VCancelled, Expected: hex.EncodeToString(c.want), Manifest: c.manifest, Line: c.line})
					}
				}
				break
			}
			algs := make([]hashing.Algorithm, len(it.checks))
			for i, c := range it.checks {
				algs[i] = c.alg
			}
			f, meta, err := filesystem.OpenWithinRoot(root, finalRoot, it.rel)
			var out FileOutcome
			status := ""
			if err != nil {
				status = openStatus(err)
				out.Err = err
			} else {
				out = HashOpenFile(ctx, f, meta, filesystem.RelJoin(root, it.rel), algs, buf, func(d int64) {
					physical += d
					t := physical
					j.Update(func(p *jobs.Progress) { p.BytesDone, p.Current = t, it.rel })
				})
			}
			for i, c := range it.checks {
				row := dto.VerifyRow{Path: it.rel, AlgorithmID: c.alg.ID, Expected: hex.EncodeToString(c.want), Manifest: c.manifest, Line: c.line}
				if status != "" {
					row.Status, row.Detail = status, ErrText(out.Err)
				} else {
					applyOutcome(&row, out, i, c.want)
				}
				v.add(row)
			}
			d := int64(idx + 1)
			j.Update(func(p *jobs.Progress) { p.FilesDone = d })
		}
		if reportExtra && ctx.Err() == nil {
			j.Update(func(p *jobs.Progress) { p.Phase = "scanning for extra files" })
			opts := filesystem.ScanOptions{Recursive: true, ChecksumSuffixes: manifest.ChecksumSuffixes(), ChecksumNames: manifest.ChecksumNames(),
				AlwaysExclude: func(r string) bool { return manifestKeys[r] }}
			res, err := filesystem.Scan(ctx, root, opts, nil)
			if err == nil {
				for _, e := range res.Entries {
					if items[filesystem.FoldKey(e.Rel)] == nil {
						v.add(dto.VerifyRow{Path: e.Rel, Status: VExtra, Detail: "present on disk but not listed in any selected manifest"})
					}
				}
			} else if ctx.Err() == nil {
				v.mu.Lock()
				v.Result.Warnings = append(v.Result.Warnings, "extra-file scan failed: "+ErrText(err))
				v.mu.Unlock()
			}
		}
		v.finish(j, ctx)
		return nil
	})
}

// VerifyBytes compares in-memory bytes with an expected digest.
func VerifyBytes(data []byte, algID, expected string) dto.CompareResult {
	a, ok := hashing.Lookup(algID)
	if !ok {
		return dto.CompareResult{Error: "choose an algorithm explicitly"}
	}
	want, format, err := hashing.ParseExpected(a, expected)
	if err != nil {
		return dto.CompareResult{Error: err.Error()}
	}
	got := hashing.Sum(a, data)
	return dto.CompareResult{OK: true, Match: hashing.Equal(got, want), ExpectedHex: hex.EncodeToString(want), ActualHex: hex.EncodeToString(got), ExpectedFormat: format, Bytes: i64(int64(len(data)))}
}

// CompareHex compares an expected digest string with an actual hex digest.
func CompareHex(algID, expected, actualHex string) dto.CompareResult {
	a, ok := hashing.Lookup(algID)
	if !ok {
		return dto.CompareResult{Error: "unknown algorithm"}
	}
	want, format, err := hashing.ParseExpected(a, expected)
	if err != nil {
		return dto.CompareResult{Error: err.Error()}
	}
	got, err := hex.DecodeString(actualHex)
	if err != nil || len(got) != a.DigestBytes {
		return dto.CompareResult{Error: "invalid actual digest"}
	}
	return dto.CompareResult{OK: true, Match: hashing.Equal(got, want), ExpectedHex: hex.EncodeToString(want), ActualHex: actualHex, ExpectedFormat: format}
}
