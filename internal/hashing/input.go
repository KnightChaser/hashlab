package hashing

import (
	"encoding/base64"
	"errors"
	"fmt"
	"strings"
	"unicode/utf8"
)

// MaxInteractiveBytes caps text-workspace effective input (1 MiB).
const MaxInteractiveBytes = 1 << 20

// Input formats.
const (
	InputUTF8   = "utf8"
	InputHex    = "hex"
	InputBase64 = "base64"
)

// Line ending handling for UTF-8 input.
const (
	LineEndingAsIs = "asis" // bytes exactly as received (WebView textareas deliver LF)
	LineEndingLF   = "lf"   // convert CRLF and lone CR to LF
	LineEndingCRLF = "crlf" // convert every line break to CRLF
)

// ErrTooLarge is returned when effective bytes exceed MaxInteractiveBytes.
var ErrTooLarge = fmt.Errorf("input exceeds the %d byte interactive limit; use the Files workspace for larger data", MaxInteractiveBytes)

// InputStats describes effective input bytes.
type InputStats struct {
	Bytes      int64
	CodePoints int64 // -1 when not meaningful (non-UTF-8 input)
	Lines      int64 // -1 when not meaningful
	Encoding   string
}

// DecodeInput converts user input into the exact effective bytes to hash.
// No trimming, normalization or newline insertion is applied for UTF-8. The
// caller must have already rejected unpaired UTF-16 surrogates; the Go side
// additionally rejects invalid UTF-8.
func DecodeInput(text, format, lineEnding string) ([]byte, InputStats, error) {
	var data []byte
	stats := InputStats{CodePoints: -1, Lines: -1}
	switch format {
	case InputUTF8, "":
		if !utf8.ValidString(text) {
			return nil, stats, errors.New("input is not valid UTF-8")
		}
		switch lineEnding {
		case LineEndingAsIs, "":
		case LineEndingLF:
			text = toLF(text)
		case LineEndingCRLF:
			text = strings.ReplaceAll(toLF(text), "\n", "\r\n")
		default:
			return nil, stats, fmt.Errorf("unknown line ending mode %q", lineEnding)
		}
		data = []byte(text)
		stats.Encoding = "UTF-8 (no BOM)"
		stats.CodePoints = int64(utf8.RuneCount(data))
		stats.Lines = countLines(text)
	case InputHex:
		b, err := DecodeHexInput(text)
		if err != nil {
			return nil, stats, err
		}
		data = b
		stats.Encoding = "Raw bytes (hex input)"
	case InputBase64:
		b, err := DecodeBase64Input(text)
		if err != nil {
			return nil, stats, err
		}
		data = b
		stats.Encoding = "Raw bytes (Base64 input)"
	default:
		return nil, stats, fmt.Errorf("unknown input format %q", format)
	}
	if len(data) > MaxInteractiveBytes {
		return nil, stats, ErrTooLarge
	}
	stats.Bytes = int64(len(data))
	return data, stats, nil
}

func toLF(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}

// countLines counts lines as displayed: empty input has 0 lines; otherwise
// the number of line breaks plus one (a trailing break starts an empty line).
func countLines(s string) int64 {
	if s == "" {
		return 0
	}
	var n int64 = 1
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\n':
			n++
		case '\r':
			if i+1 < len(s) && s[i+1] == '\n' {
				i++
			}
			n++
		}
	}
	return n
}

// DecodeHexInput parses whitespace-delimited or contiguous hexadecimal byte
// pairs. An optional "0x" prefix is not accepted, to avoid ambiguity.
func DecodeHexInput(s string) ([]byte, error) {
	out := make([]byte, 0, len(s)/2)
	var hi byte
	have := false
	for i := 0; i < len(s); i++ {
		c := s[i]
		if c == ' ' || c == '\t' || c == '\n' || c == '\r' {
			if have {
				return nil, fmt.Errorf("hex input: incomplete byte before position %d", i+1)
			}
			continue
		}
		v, ok := hexVal(c)
		if !ok {
			r, _ := utf8.DecodeRuneInString(s[i:])
			return nil, fmt.Errorf("hex input: invalid character %q at position %d", r, i+1)
		}
		if !have {
			hi = v
			have = true
		} else {
			out = append(out, hi<<4|v)
			have = false
		}
		if len(out) > MaxInteractiveBytes {
			return nil, ErrTooLarge
		}
	}
	if have {
		return nil, errors.New("hex input: odd number of hex digits")
	}
	return out, nil
}

// DecodeBase64Input validates and decodes standard padded Base64. ASCII
// whitespace (e.g. line wrapping) between characters is ignored.
func DecodeBase64Input(s string) ([]byte, error) {
	clean := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\n', '\r':
			return -1
		}
		return r
	}, s)
	if len(clean) > (MaxInteractiveBytes/3+1)*4 {
		return nil, ErrTooLarge
	}
	b, err := base64.StdEncoding.Strict().DecodeString(clean)
	if err != nil {
		return nil, fmt.Errorf("Base64 input: %v (standard alphabet with '=' padding required)", err)
	}
	return b, nil
}

func hexVal(c byte) (byte, bool) {
	switch {
	case c >= '0' && c <= '9':
		return c - '0', true
	case c >= 'a' && c <= 'f':
		return c - 'a' + 10, true
	case c >= 'A' && c <= 'F':
		return c - 'A' + 10, true
	}
	return 0, false
}
