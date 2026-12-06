// Package manifest implements GNU coreutils compatible checksum manifests:
// formatting, strict parsing, relative path safety, naming conventions and
// atomic publication.
package manifest

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"strings"
	"unicode/utf8"

	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
)

// FormatLine renders one GNU binary-mode line: digest + " *" + path + "\n".
// Names containing backslash, LF or CR use the GNU escaped form: a leading
// backslash, and "\\", "\n", "\r" escapes in the name.
func FormatLine(hexDigest, relPath string) string {
	if strings.ContainsAny(relPath, "\\\n\r") {
		r := strings.NewReplacer(`\`, `\\`, "\n", `\n`, "\r", `\r`)
		return `\` + hexDigest + " *" + r.Replace(relPath) + "\n"
	}
	return hexDigest + " *" + relPath + "\n"
}

// Line is a parsed manifest entry.
type Line struct {
	LineNo int
	Digest []byte
	Path   string // validated, slash-separated relative path
	Binary bool
}

// Issue is a rejected or warned line.
type Issue struct {
	LineNo int
	Raw    string // sanitized excerpt for display
	Reason string
	Path   string // when known
	Fatal  bool   // invalid entry (counts against aggregate success)
}

// Parsed is the result of parsing a manifest.
type Parsed struct {
	Entries  []Line
	Issues   []Issue
	Warnings []string
	HadBOM   bool
	Lines    int
}

// MaxLineBytes bounds a single manifest line.
const MaxLineBytes = 64 << 10

// MaxManifestBytes bounds total manifest size accepted for verification.
const MaxManifestBytes = 256 << 20

// Parse reads a manifest for algorithm a. It accepts GNU binary ("digest
// *name") and text ("digest  name") lines with LF or CRLF endings and an
// optional UTF-8 BOM. File names are never trimmed.
func Parse(r io.Reader, a hashing.Algorithm) (*Parsed, error) {
	br := bufio.NewReaderSize(io.LimitReader(r, MaxManifestBytes+1), 1<<16)
	p := &Parsed{}
	var total int64
	lineNo := 0
	for {
		raw, err := readLine(br)
		if err != nil && !errors.Is(err, io.EOF) {
			if errors.Is(err, errLineTooLong) {
				lineNo++
				p.Issues = append(p.Issues, Issue{LineNo: lineNo, Reason: "line exceeds 64 KiB", Fatal: true})
				if skipErr := skipLine(br); skipErr != nil {
					break
				}
				continue
			}
			return nil, err
		}
		if raw == nil && errors.Is(err, io.EOF) {
			break
		}
		total += int64(len(raw))
		if total > MaxManifestBytes {
			return nil, fmt.Errorf("manifest exceeds %d MiB limit", MaxManifestBytes>>20)
		}
		lineNo++
		line := raw
		if lineNo == 1 && bytes.HasPrefix(line, []byte{0xEF, 0xBB, 0xBF}) {
			line = line[3:]
			p.HadBOM = true
		}
		line = bytes.TrimSuffix(line, []byte("\n"))
		line = bytes.TrimSuffix(line, []byte("\r"))
		if len(line) == 0 {
			if !errors.Is(err, io.EOF) {
				p.Warnings = append(p.Warnings, fmt.Sprintf("line %d: empty line ignored", lineNo))
			}
		} else {
			entry, issue := parseLine(line, a)
			if issue != nil {
				issue.LineNo = lineNo
				p.Issues = append(p.Issues, *issue)
			} else {
				entry.LineNo = lineNo
				p.Entries = append(p.Entries, entry)
			}
		}
		if errors.Is(err, io.EOF) {
			break
		}
	}
	p.Lines = lineNo
	dedupe(p)
	return p, nil
}

var errLineTooLong = errors.New("line too long")

func readLine(br *bufio.Reader) ([]byte, error) {
	var buf []byte
	for {
		chunk, err := br.ReadSlice('\n')
		buf = append(buf, chunk...)
		if len(buf) > MaxLineBytes {
			return nil, errLineTooLong
		}
		if err == bufio.ErrBufferFull {
			continue
		}
		if err == io.EOF {
			if len(buf) == 0 {
				return nil, io.EOF
			}
			return buf, io.EOF
		}
		return buf, err
	}
}

func skipLine(br *bufio.Reader) error {
	for {
		_, err := br.ReadSlice('\n')
		if err == bufio.ErrBufferFull {
			continue
		}
		return err
	}
}

func excerpt(b []byte) string {
	s := strings.ToValidUTF8(string(b), "\uFFFD")
	s = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f {
			return '\uFFFD'
		}
		return r
	}, s)
	if utf8.RuneCountInString(s) > 120 {
		s = string([]rune(s)[:120]) + "…"
	}
	return s
}

func parseLine(line []byte, a hashing.Algorithm) (Line, *Issue) {
	bad := func(reason string) (Line, *Issue) {
		return Line{}, &Issue{Raw: excerpt(line), Reason: reason, Fatal: true}
	}
	escaped := false
	if line[0] == '\\' {
		escaped = true
		line = line[1:]
	}
	hexLen := a.DigestBytes * 2
	if len(line) < hexLen+3 {
		return bad("malformed line (expected \"<digest> *<name>\" or \"<digest>  <name>\")")
	}
	dg := line[:hexLen]
	sum := make([]byte, a.DigestBytes)
	if _, err := hex.Decode(sum, dg); err != nil {
		if i := bytes.IndexByte(line, ' '); i > 0 && isHexBytes(line[:i]) {
			return bad(fmt.Sprintf("digest has %d hex characters; %s requires %d", i, a.Name, hexLen))
		}
		return bad("digest is not valid hexadecimal")
	}
	sep := line[hexLen]
	if sep != ' ' {
		if isHexChar(sep) {
			n := hexLen
			for n < len(line) && isHexChar(line[n]) {
				n++
			}
			return bad(fmt.Sprintf("digest has %d hex characters; %s requires %d", n, a.Name, hexLen))
		}
		return bad("malformed line: missing separator after digest")
	}
	mode := line[hexLen+1]
	if mode != '*' && mode != ' ' {
		return bad("malformed line: expected \" *\" (binary) or two spaces (text) after digest")
	}
	nameBytes := line[hexLen+2:]
	if !utf8.Valid(nameBytes) {
		return bad("file name is not valid UTF-8")
	}
	name := string(nameBytes)
	if escaped {
		u, err := unescape(name)
		if err != nil {
			return bad(err.Error())
		}
		name = u
	}
	rel, err := ValidateRelPath(name, !escaped)
	if err != nil {
		return Line{}, &Issue{Raw: excerpt(line), Reason: "unsafe path: " + err.Error(), Path: excerpt([]byte(name)), Fatal: true}
	}
	return Line{Digest: sum, Path: rel, Binary: mode == '*'}, nil
}

func isHexChar(c byte) bool {
	return c >= '0' && c <= '9' || c >= 'a' && c <= 'f' || c >= 'A' && c <= 'F'
}

func isHexBytes(b []byte) bool {
	for _, c := range b {
		if !isHexChar(c) {
			return false
		}
	}
	return len(b) > 0
}

func unescape(s string) (string, error) {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c != '\\' {
			b.WriteByte(c)
			continue
		}
		if i+1 >= len(s) {
			return "", errors.New("dangling escape in file name")
		}
		i++
		switch s[i] {
		case '\\':
			b.WriteByte('\\')
		case 'n':
			b.WriteByte('\n')
		case 'r':
			b.WriteByte('\r')
		default:
			return "", fmt.Errorf("unsupported escape \\%c in file name", s[i])
		}
	}
	return b.String(), nil
}

// ValidateRelPath checks a manifest path and returns it slash-normalized.
// When backslashIsSeparator is true (unescaped GNU lines), "\" is treated as
// a Windows directory separator after parsing.
func ValidateRelPath(p string, backslashIsSeparator bool) (string, error) {
	if p == "" {
		return "", errors.New("empty path")
	}
	if backslashIsSeparator {
		p = strings.ReplaceAll(p, `\`, "/")
	} else if strings.Contains(p, `\`) {
		return "", errors.New("backslash in file name is not representable on Windows")
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("control character in path")
		}
		switch r {
		case ':':
			return "", errors.New("drive letter or alternate data stream (\":\") not allowed")
		case '<', '>', '"', '|', '?', '*':
			return "", fmt.Errorf("character %q not allowed in Windows file names", r)
		}
	}
	if strings.HasPrefix(p, "/") {
		return "", errors.New("absolute path not allowed")
	}
	parts := strings.Split(p, "/")
	for _, c := range parts {
		switch {
		case c == "":
			return "", errors.New("empty path component")
		case c == "." || c == "..":
			return "", errors.New("\".\" or \"..\" component not allowed")
		case strings.HasSuffix(c, ".") || strings.HasSuffix(c, " "):
			return "", errors.New("component with trailing dot or space is ambiguous on Windows")
		case filesystem.IsReservedName(c):
			return "", errors.New("reserved device name")
		}
	}
	return p, nil
}

func dedupe(p *Parsed) {
	type seen struct {
		idx    int
		digest []byte
		path   string
	}
	byKey := map[string]*seen{}
	conflicted := map[string]bool{}
	out := p.Entries[:0:0]
	for _, e := range p.Entries {
		k := filesystem.FoldKey(e.Path)
		if s, ok := byKey[k]; ok {
			if s.path == e.Path && bytes.Equal(s.digest, e.Digest) {
				p.Warnings = append(p.Warnings, fmt.Sprintf("line %d: duplicate of line %d ignored", e.LineNo, p.Entries[s.idx].LineNo))
				continue
			}
			reason := "conflicting duplicate entry"
			if s.path != e.Path {
				reason = "case-insensitive path collision on Windows"
			}
			conflicted[k] = true
			p.Issues = append(p.Issues, Issue{LineNo: e.LineNo, Path: e.Path, Reason: reason, Fatal: true})
			continue
		}
		byKey[k] = &seen{idx: len(out), digest: e.Digest, path: e.Path}
		out = append(out, e)
	}
	final := out[:0:0]
	for _, e := range out {
		if conflicted[filesystem.FoldKey(e.Path)] {
			p.Issues = append(p.Issues, Issue{LineNo: e.LineNo, Path: e.Path, Reason: "conflicting duplicate entry", Fatal: true})
			continue
		}
		final = append(final, e)
	}
	p.Entries = final
}
