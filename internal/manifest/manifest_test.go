package manifest

import (
	"bytes"
	"encoding/hex"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/KnightChaser/hashlab/internal/hashing"
)

const (
	emptySHA256 = "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	abcSHA256   = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"
)

func sha256Alg() hashing.Algorithm { a, _ := hashing.Lookup("sha256"); return a }

func TestFormatLine(t *testing.T) {
	if got := FormatLine(emptySHA256, "empty.txt"); got != emptySHA256+" *empty.txt\n" {
		t.Fatalf("got %q", got)
	}
	if got := FormatLine(abcSHA256, "sub/abc.txt"); got != abcSHA256+" *sub/abc.txt\n" {
		t.Fatalf("got %q", got)
	}
	if got := FormatLine("ab", "a\\b\nc"); got != `\ab *a\\b\nc`+"\n" {
		t.Fatalf("escaped got %q", got)
	}
	if got := FormatLine("ab", " lead and trail "); got != "ab * lead and trail \n" {
		t.Fatalf("spaces got %q", got)
	}
}

func parse(t *testing.T, s string) *Parsed {
	t.Helper()
	p, err := Parse(strings.NewReader(s), sha256Alg())
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestParseValidForms(t *testing.T) {
	s := "\ufeff" + emptySHA256 + " *empty.txt\r\n" +
		strings.ToUpper(abcSHA256) + "  sub/abc.txt\n" +
		abcSHA256 + " *name with  spaces .txt\n" +
		abcSHA256 + " *한글/café 😀.bin\n" +
		abcSHA256 + ` *win\style\path.txt` + "\n" +
		`\` + abcSHA256 + ` *esc\nname` + "\n"
	p := parse(t, s)
	if len(p.Issues) != 1 {
		t.Fatalf("issues: %+v", p.Issues)
	}
	// Escaped newline in a name is not representable on Windows; rejected.
	if !strings.Contains(p.Issues[0].Reason, "control character") {
		t.Fatalf("issue: %+v", p.Issues[0])
	}
	if !p.HadBOM || len(p.Entries) != 5 {
		t.Fatalf("entries %d bom %v", len(p.Entries), p.HadBOM)
	}
	want := []string{"empty.txt", "sub/abc.txt", "name with  spaces .txt", "한글/café 😀.bin", "win/style/path.txt"}
	for i, e := range p.Entries {
		if e.Path != want[i] {
			t.Errorf("entry %d path %q want %q", i, e.Path, want[i])
		}
	}
	if !p.Entries[0].Binary || p.Entries[1].Binary {
		t.Fatal("binary/text mode not recognised")
	}
	if hex.EncodeToString(p.Entries[1].Digest) != abcSHA256 {
		t.Fatal("uppercase digest not decoded")
	}
}

func TestParseRejects(t *testing.T) {
	bad := map[string]string{
		"short digest":   abcSHA256[:60] + " *a.txt",
		"long digest":    abcSHA256 + "00 *a.txt",
		"invalid hex":    "z" + abcSHA256[1:] + " *a.txt",
		"no separator":   abcSHA256 + "*a.txt",
		"one space":      abcSHA256 + " a.txt",
		"dotdot":         abcSHA256 + " *../x",
		"dotdot inner":   abcSHA256 + " *a/../../x",
		"abs":            abcSHA256 + " */etc/passwd",
		"drive":          abcSHA256 + " *C:/Windows/win.ini",
		"drive rel":      abcSHA256 + " *C:x",
		"unc":            abcSHA256 + ` *\\server\share\x`,
		"backslash root": abcSHA256 + ` *\Windows\x`,
		"device":         abcSHA256 + " *CON",
		"device ext":     abcSHA256 + " *dir/nul.txt",
		"ads":            abcSHA256 + " *file.txt:secret",
		"trailing dot":   abcSHA256 + " *file.",
		"trailing space": abcSHA256 + " *dir /file",
		"empty name":     abcSHA256 + " *",
		"double slash":   abcSHA256 + " *a//b",
		"wildcard":       abcSHA256 + " *a*.txt",
		"bad escape":     `\` + abcSHA256 + ` *a\tb`,
		"nul":            abcSHA256 + " *a\x00b",
		"invalid utf8":   abcSHA256 + " *a\xff",
		"bsd style":      "SHA256 (a.txt) = " + abcSHA256,
	}
	for name, line := range bad {
		p := parse(t, line+"\n")
		if len(p.Entries) != 0 || len(p.Issues) != 1 || !p.Issues[0].Fatal {
			t.Errorf("%s: entries=%v issues=%+v", name, p.Entries, p.Issues)
		}
	}
}

func TestDuplicates(t *testing.T) {
	p := parse(t, abcSHA256+" *a.txt\n"+abcSHA256+" *a.txt\n")
	if len(p.Entries) != 1 || len(p.Warnings) != 1 || len(p.Issues) != 0 {
		t.Fatalf("identical duplicate: %+v", p)
	}
	p = parse(t, abcSHA256+" *a.txt\n"+emptySHA256+" *a.txt\n"+abcSHA256+" *b.txt\n")
	if len(p.Entries) != 1 || p.Entries[0].Path != "b.txt" || len(p.Issues) != 2 {
		t.Fatalf("conflict: %+v", p)
	}
	p = parse(t, abcSHA256+" *Readme.TXT\n"+abcSHA256+" *readme.txt\n")
	if len(p.Entries) != 0 || len(p.Issues) != 2 {
		t.Fatalf("case collision: %+v", p)
	}
}

func TestEmptyManifest(t *testing.T) {
	p := parse(t, "")
	if len(p.Entries) != 0 || len(p.Issues) != 0 || p.Lines != 0 {
		t.Fatalf("%+v", p)
	}
}

func TestDetect(t *testing.T) {
	cases := map[string][]string{
		"SHA256SUMS.sha256":         {"sha256"},
		"SHA512SUMS":                {"sha512"},
		"doc.pdf.sha512":            {"sha512"},
		"x.sha512-256":              {"sha512-256"},
		"x.sha3-256":                {"sha3-256"},
		"BLAKE3-256SUMS.blake3-256": {"blake3-256"},
		"file.sha256sum":            {"sha256"},
		"B2SUMS":                    {"blake2b-512", "blake2b-256"},
		"checksums.txt":             nil,
		"SHA256SUMS.sha256.partial": {"sha256"},
	}
	for name, want := range cases {
		got := Detect(name)
		var ids []string
		for _, a := range got {
			ids = append(ids, a.ID)
		}
		if strings.Join(ids, ",") != strings.Join(want, ",") {
			t.Errorf("Detect(%s) = %v want %v", name, ids, want)
		}
	}
	a, _ := hashing.Lookup("sha3-256")
	if ConsolidatedName(a) != "SHA3-256SUMS.sha3-256" || ConsolidatedName(sha256Alg()) != "SHA256SUMS.sha256" {
		t.Fatal("consolidated names")
	}
	if SidecarName("document.pdf", sha256Alg()) != "document.pdf.sha256" {
		t.Fatal("sidecar name")
	}
}

func TestWriteAtomic(t *testing.T) {
	dir := t.TempDir()
	dest := filepath.Join(dir, "SHA256SUMS.sha256")
	w := func(s string) func(io.Writer) error {
		return func(wr io.Writer) error { _, err := io.WriteString(wr, s); return err }
	}
	if err := WriteAtomic(dest, false, w("one\n")); err != nil {
		t.Fatal(err)
	}
	if err := WriteAtomic(dest, false, w("two\n")); !errors.Is(err, ErrExists) {
		t.Fatalf("no-clobber violated: %v", err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "one\n" {
		t.Fatalf("existing output modified: %q", b)
	}
	if err := WriteAtomic(dest, true, w("three\n")); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "three\n" {
		t.Fatalf("overwrite failed: %q", b)
	}
	// Failing writer leaves no temp files and no destination change.
	boom := errors.New("boom")
	if err := WriteAtomic(dest, true, func(io.Writer) error { return boom }); !errors.Is(err, boom) {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(dest); string(b) != "three\n" {
		t.Fatal("destination changed after failed write")
	}
	// Directory destination refused even with overwrite.
	os.Mkdir(filepath.Join(dir, "d"), 0o755)
	if err := WriteAtomic(filepath.Join(dir, "d"), true, w("x")); err == nil {
		t.Fatal("directory replaced")
	}
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), ".hashlab-tmp-") {
			t.Fatalf("temp file left behind: %s", e.Name())
		}
	}
}

// TestGNUCompatibility checks the generated format with GNU sha256sum -c
// when available (e.g. from Git for Windows). Skipped otherwise.
func TestGNUCompatibility(t *testing.T) {
	tool, err := exec.LookPath("sha256sum")
	if err != nil {
		for _, c := range []string{`C:\Program Files\Git\usr\bin\sha256sum.exe`} {
			if _, e := os.Stat(c); e == nil {
				tool = c
			}
		}
	}
	if tool == "" {
		t.Skip("GNU sha256sum not available")
	}
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "empty.txt"), nil, 0o644)
	os.MkdirAll(filepath.Join(dir, "sub dir"), 0o755)
	os.WriteFile(filepath.Join(dir, "sub dir", "abc.txt"), []byte("abc"), 0o644)
	var buf bytes.Buffer
	buf.WriteString(FormatLine(emptySHA256, "empty.txt"))
	buf.WriteString(FormatLine(abcSHA256, "sub dir/abc.txt"))
	os.WriteFile(filepath.Join(dir, "SHA256SUMS.sha256"), buf.Bytes(), 0o644)
	cmd := exec.Command(tool, "--strict", "-c", "SHA256SUMS.sha256")
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("GNU sha256sum rejected manifest: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "empty.txt: OK") || !strings.Contains(string(out), "sub dir/abc.txt: OK") {
		t.Fatalf("unexpected output: %s", out)
	}
	// GNU-generated manifest parses identically.
	cmd = exec.Command(tool, "-b", "empty.txt", "sub dir/abc.txt")
	cmd.Dir = dir
	gen, err := cmd.Output()
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(gen, buf.Bytes()) {
		t.Fatalf("GNU output differs:\n%q\n%q", gen, buf.Bytes())
	}
	t.Logf("verified with %s", tool)
}
