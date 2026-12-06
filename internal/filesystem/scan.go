package filesystem

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// TempPrefix marks HashLab temporary files; they are always excluded.
const TempPrefix = ".hashlab-tmp-"

// ScanOptions control enumeration and filtering.
type ScanOptions struct {
	Recursive            bool
	IncludeGlobs         []string // empty = include all
	ExcludeGlobs         []string
	IncludeExtensions    []string // without dot; empty = all
	ExcludeExtensions    []string
	ExcludeHidden        bool
	ExcludeSystem        bool
	IncludeChecksumFiles bool
	// ChecksumSuffixes / ChecksumNames list known generated checksum
	// artifacts (lowercase); excluded unless IncludeChecksumFiles.
	ChecksumSuffixes []string
	ChecksumNames    []string
	// AlwaysExclude receives the folded relative path; returning true
	// excludes the file regardless of other options (planned outputs).
	AlwaysExclude func(foldedRel string) bool
}

// Entry is a scanned regular file.
type Entry struct {
	Rel     string // slash-separated relative path
	Size    int64
	ModTime time.Time
}

// Skip records an item that is not hashed.
type Skip struct {
	Rel     string
	Reason  string
	IsError bool // true when the item could not be examined (scan error)
}

// ScanResult is the outcome of Scan.
type ScanResult struct {
	Root       string
	Entries    []Entry
	Skipped    []Skip
	TotalBytes int64
	Dirs       int64
	Errors     int64
}

// Skip reasons.
const (
	ReasonReparse  = "reparse point (link/junction/placeholder) not followed"
	ReasonSpecial  = "special file"
	ReasonFilter   = "excluded by filter"
	ReasonHidden   = "hidden file excluded"
	ReasonSystem   = "system file excluded"
	ReasonChecksum = "existing checksum file excluded"
	ReasonOutput   = "planned output or temporary file"
	ReasonUnsafe   = "name not representable safely"
)

// Scan enumerates root deterministically. Directory reparse points are never
// followed. Results are sorted by relative path in ordinal UTF-8 byte order.
func Scan(ctx context.Context, root string, opts ScanOptions, progress func(files int64, bytes int64)) (*ScanResult, error) {
	res := &ScanResult{Root: root}
	f := newFilter(opts)
	var walk func(dirAbs, dirRel string) error
	walk = func(dirAbs, dirRel string) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		res.Dirs++
		ents, err := os.ReadDir(dirAbs)
		if err != nil {
			if dirRel == "" {
				return fmt.Errorf("cannot read root folder: %w", err)
			}
			res.Skipped = append(res.Skipped, Skip{Rel: dirRel + "/", Reason: "cannot read directory: " + simplifyErr(err), IsError: true})
			res.Errors++
			// entries already read (partial listing) are still examined
		}
		for _, de := range ents {
			if err := ctx.Err(); err != nil {
				return err
			}
			name := de.Name()
			rel := name
			if dirRel != "" {
				rel = dirRel + "/" + name
			}
			info, err := de.Info()
			if err != nil {
				if errors.Is(err, os.ErrNotExist) {
					continue // removed during the scan
				}
				res.Skipped = append(res.Skipped, Skip{Rel: rel, Reason: "cannot stat: " + simplifyErr(err), IsError: true})
				res.Errors++
				continue
			}
			attrs := entryAttributes(info)
			if attrs&AttrReparse != 0 || info.Mode()&os.ModeSymlink != 0 {
				res.Skipped = append(res.Skipped, Skip{Rel: rel, Reason: ReasonReparse})
				continue
			}
			if info.IsDir() {
				if opts.Recursive {
					if err := walk(filepath.Join(dirAbs, name), rel); err != nil {
						return err
					}
				}
				continue
			}
			if !info.Mode().IsRegular() || attrs&AttrDevice != 0 {
				res.Skipped = append(res.Skipped, Skip{Rel: rel, Reason: ReasonSpecial})
				continue
			}
			if strings.ContainsAny(name, "\\:") || IsReservedName(name) {
				res.Skipped = append(res.Skipped, Skip{Rel: rel, Reason: ReasonUnsafe})
				continue
			}
			if reason := f.exclude(rel, name, attrs); reason != "" {
				res.Skipped = append(res.Skipped, Skip{Rel: rel, Reason: reason})
				continue
			}
			res.Entries = append(res.Entries, Entry{Rel: rel, Size: info.Size(), ModTime: info.ModTime()})
			res.TotalBytes += info.Size()
			if progress != nil && len(res.Entries)%256 == 0 {
				progress(int64(len(res.Entries)), res.TotalBytes)
			}
		}
		return nil
	}
	if err := walk(root, ""); err != nil {
		return nil, err
	}
	sort.Slice(res.Entries, func(i, j int) bool { return res.Entries[i].Rel < res.Entries[j].Rel })
	sort.SliceStable(res.Skipped, func(i, j int) bool { return res.Skipped[i].Rel < res.Skipped[j].Rel })
	if progress != nil {
		progress(int64(len(res.Entries)), res.TotalBytes)
	}
	return res, nil
}

func simplifyErr(err error) string {
	var pe *os.PathError
	if errors.As(err, &pe) {
		return pe.Err.Error()
	}
	return err.Error()
}

type filter struct {
	o                       ScanOptions
	incG, excG              []string
	incExt, excExt          map[string]bool
	ckSuffixes              []string
	ckNames                 map[string]bool
}

func newFilter(o ScanOptions) *filter {
	f := &filter{o: o, incExt: map[string]bool{}, excExt: map[string]bool{}, ckNames: map[string]bool{}}
	for _, g := range o.IncludeGlobs {
		if g = strings.TrimSpace(g); g != "" {
			f.incG = append(f.incG, strings.ToLower(strings.ReplaceAll(g, `\`, "/")))
		}
	}
	for _, g := range o.ExcludeGlobs {
		if g = strings.TrimSpace(g); g != "" {
			f.excG = append(f.excG, strings.ToLower(strings.ReplaceAll(g, `\`, "/")))
		}
	}
	for _, e := range o.IncludeExtensions {
		if e = normExt(e); e != "" {
			f.incExt[e] = true
		}
	}
	for _, e := range o.ExcludeExtensions {
		if e = normExt(e); e != "" {
			f.excExt[e] = true
		}
	}
	for _, s := range o.ChecksumSuffixes {
		f.ckSuffixes = append(f.ckSuffixes, strings.ToLower(s))
	}
	for _, n := range o.ChecksumNames {
		f.ckNames[strings.ToLower(n)] = true
	}
	return f
}

func normExt(e string) string {
	return strings.ToLower(strings.TrimPrefix(strings.TrimSpace(e), "."))
}

func extOf(nameLower string) string {
	if i := strings.LastIndexByte(nameLower, '.'); i >= 0 {
		return nameLower[i+1:]
	}
	return ""
}

// exclude returns a skip reason, or "" to include the file.
func (f *filter) exclude(rel, name string, attrs uint32) string {
	relL := FoldKey(rel)
	nameL := FoldKey(name)
	if strings.HasPrefix(nameL, TempPrefix) || (f.o.AlwaysExclude != nil && f.o.AlwaysExclude(relL)) {
		return ReasonOutput
	}
	if !f.o.IncludeChecksumFiles && f.isChecksum(nameL) {
		return ReasonChecksum
	}
	if f.o.ExcludeHidden && attrs&AttrHidden != 0 {
		return ReasonHidden
	}
	if f.o.ExcludeSystem && attrs&AttrSystem != 0 {
		return ReasonSystem
	}
	if len(f.incG) > 0 || len(f.incExt) > 0 {
		in := f.incExt[extOf(nameL)]
		for _, g := range f.incG {
			if in {
				break
			}
			in = matchTarget(g, relL, nameL)
		}
		if !in {
			return ReasonFilter
		}
	}
	if f.excExt[extOf(nameL)] {
		return ReasonFilter
	}
	for _, g := range f.excG {
		if matchTarget(g, relL, nameL) {
			return ReasonFilter
		}
	}
	return ""
}

func (f *filter) isChecksum(nameL string) bool {
	base := strings.TrimSuffix(nameL, ".partial")
	if f.ckNames[base] {
		return true
	}
	for _, s := range f.ckSuffixes {
		if strings.HasSuffix(base, s) {
			return true
		}
	}
	return false
}

// matchTarget applies a glob to the basename when the pattern has no "/",
// otherwise to the full relative path.
func matchTarget(pattern, relL, nameL string) bool {
	if strings.Contains(pattern, "/") {
		return MatchGlob(pattern, relL)
	}
	return MatchGlob(pattern, nameL)
}

// MatchGlob matches slash-separated paths. "*" matches any run of characters
// except "/", "?" matches one character except "/", and "**" matches any run
// including "/" (a "**/" prefix also matches zero directories). Matching is
// byte-exact on the inputs; callers lowercase both for case-insensitivity.
func MatchGlob(pattern, s string) bool {
	return globMatch([]rune(pattern), []rune(s))
}

func globMatch(p, s []rune) bool {
	for len(p) > 0 {
		switch {
		case len(p) >= 2 && p[0] == '*' && p[1] == '*':
			rest := p[2:]
			if len(rest) > 0 && rest[0] == '/' {
				// "**/" may match zero directories
				if globMatch(rest[1:], s) {
					return true
				}
			}
			for i := 0; i <= len(s); i++ {
				if globMatch(rest, s[i:]) {
					return true
				}
			}
			return false
		case p[0] == '*':
			for i := 0; i <= len(s); i++ {
				if globMatch(p[1:], s[i:]) {
					return true
				}
				if i < len(s) && s[i] == '/' {
					break
				}
			}
			return false
		case p[0] == '?':
			if len(s) == 0 || s[0] == '/' {
				return false
			}
		default:
			if len(s) == 0 || s[0] != p[0] {
				return false
			}
		}
		p, s = p[1:], s[1:]
	}
	return len(s) == 0
}
