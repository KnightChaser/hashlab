package filesystem

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func makeJunction(t *testing.T, link, target string) bool {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		t.Logf("junction creation unavailable: %v %s", err, out)
		return false
	}
	return true
}

func TestCheckLocalPath(t *testing.T) {
	bad := []string{`\\.\PhysicalDrive0`, `\\?\C:\x`, `C:\dir\CON`, `C:\dir\nul.txt`, `C:\a\file.txt:stream`, `relative\x`, "", `C:\a` + "\x00"}
	for _, p := range bad {
		if _, err := CheckLocalPath(p); err == nil {
			t.Errorf("CheckLocalPath(%q) accepted", p)
		}
	}
	for _, p := range []string{`C:\Users\x\한글 파일.txt`, `\\server\share\file.bin`, `D:\con-test\console.txt`} {
		if _, err := CheckLocalPath(p); err != nil {
			t.Errorf("CheckLocalPath(%q) rejected: %v", p, err)
		}
	}
}

func TestOpenRegularAndStability(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "café 😀.txt")
	write(t, p, "hello")
	f, meta, err := OpenRegular(p)
	if err != nil {
		t.Fatal(err)
	}
	data, _ := io.ReadAll(f)
	if string(data) != "hello" || meta.Size != 5 || !meta.HasID {
		t.Fatalf("unexpected read/meta: %q %+v", data, meta)
	}
	if err := CheckStable(f, p, meta, 5); err != nil {
		t.Fatalf("unchanged file reported unstable: %v", err)
	}
	// Modify through another handle while ours is open.
	time.Sleep(20 * time.Millisecond)
	w, err := os.OpenFile(p, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	w.WriteString(" world")
	w.Close()
	if err := CheckStable(f, p, meta, 5); !errors.Is(err, ErrChanged) {
		t.Fatalf("modification not detected: %v", err)
	}
	f.Close()

	// Directory and missing file rejected.
	if _, _, err := OpenRegular(dir); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("directory accepted: %v", err)
	}
	if _, _, err := OpenRegular(filepath.Join(dir, "missing")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("missing file: %v", err)
	}
	// Zero-byte file.
	z := filepath.Join(dir, "empty")
	write(t, z, "")
	f, meta, err = OpenRegular(z)
	if err != nil || meta.Size != 0 {
		t.Fatalf("zero-byte: %v", err)
	}
	f.Close()
}

func TestReplacementDetected(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.bin")
	write(t, p, "one")
	f, meta, err := OpenRegular(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	io.ReadAll(f)
	if err := os.Rename(p, p+".old"); err != nil {
		t.Fatal(err)
	}
	write(t, p, "two")
	if err := CheckStable(f, p, meta, 3); !errors.Is(err, ErrChanged) {
		t.Fatalf("replacement not detected: %v", err)
	}
}

func TestJunctionNotFollowed(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	write(t, filepath.Join(root, "inside.txt"), "in")
	write(t, filepath.Join(outside, "secret.txt"), "secret")
	if !makeJunction(t, filepath.Join(root, "link"), outside) {
		t.Skip("cannot create junction in this environment")
	}
	finalRoot, err := ResolveRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	res, err := Scan(context.Background(), root, ScanOptions{Recursive: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 || res.Entries[0].Rel != "inside.txt" {
		t.Fatalf("entries = %+v", res.Entries)
	}
	foundSkip := false
	for _, s := range res.Skipped {
		if s.Rel == "link" && s.Reason == ReasonReparse {
			foundSkip = true
		}
	}
	if !foundSkip {
		t.Fatalf("junction not reported as skipped: %+v", res.Skipped)
	}
	if _, _, err := OpenWithinRoot(root, finalRoot, "link/secret.txt"); !errors.Is(err, ErrReparsePoint) {
		t.Fatalf("junction escape not blocked: %v", err)
	}
	// Opening the junction itself as a file is rejected.
	if _, _, err := OpenRegular(filepath.Join(root, "link")); err == nil {
		t.Fatal("junction opened as a regular file")
	}
	f, _, err := OpenWithinRoot(root, finalRoot, "inside.txt")
	if err != nil {
		t.Fatalf("legit file rejected: %v", err)
	}
	f.Close()
}

func TestSymlinkRejected(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target.txt")
	write(t, target, "t")
	link := filepath.Join(dir, "link.txt")
	if err := os.Symlink(target, link); err != nil {
		t.Skipf("symlink creation requires privilege or Developer Mode: %v", err)
	}
	if _, _, err := OpenRegular(link); !errors.Is(err, ErrReparsePoint) {
		t.Fatalf("symlink followed: %v", err)
	}
	res, err := Scan(context.Background(), dir, ScanOptions{Recursive: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Entries) != 1 {
		t.Fatalf("symlink included in scan: %+v", res.Entries)
	}
}

func setHidden(t *testing.T, p string) {
	p16, _ := syscall.UTF16PtrFromString(p)
	if err := syscall.SetFileAttributes(p16, syscall.FILE_ATTRIBUTE_HIDDEN); err != nil {
		t.Fatal(err)
	}
}

func TestScanFiltersAndOrdering(t *testing.T) {
	root := t.TempDir()
	files := []string{"b.txt", "a b.txt", "A.txt", "sub/z.jpg", "sub/deep/x.JPG", "한글.txt", "notes.sha256", "SHA256SUMS", "SHA256SUMS.sha256", "keep.txt", "hidden.dat", ".hashlab-tmp-123"}
	for _, f := range files {
		write(t, filepath.Join(root, filepath.FromSlash(f)), f)
	}
	setHidden(t, filepath.Join(root, "hidden.dat"))
	ck := ScanOptions{Recursive: true, ChecksumSuffixes: []string{".sha256", ".sha512"}, ChecksumNames: []string{"sha256sums", "sha512sums"}}
	res, err := Scan(context.Background(), root, ck, nil)
	if err != nil {
		t.Fatal(err)
	}
	got := rels(res)
	want := "A.txt|a b.txt|b.txt|hidden.dat|keep.txt|sub/deep/x.JPG|sub/z.jpg|한글.txt"
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
	o := ck
	o.ExcludeHidden = true
	o.IncludeExtensions = []string{"JPG"}
	res, _ = Scan(context.Background(), root, o, nil)
	if rels(res) != "sub/deep/x.JPG|sub/z.jpg" {
		t.Fatalf("extension include: %s", rels(res))
	}
	o = ck
	o.ExcludeGlobs = []string{"sub/**", "?.txt"}
	res, _ = Scan(context.Background(), root, o, nil)
	if rels(res) != "a b.txt|hidden.dat|keep.txt|한글.txt" {
		t.Fatalf("exclude globs: %s", rels(res))
	}
	o = ck
	o.Recursive = false
	o.IncludeChecksumFiles = true
	o.AlwaysExclude = func(r string) bool { return r == "sha256sums.sha256" }
	res, _ = Scan(context.Background(), root, o, nil)
	if rels(res) != "A.txt|SHA256SUMS|a b.txt|b.txt|hidden.dat|keep.txt|notes.sha256|한글.txt" {
		t.Fatalf("non-recursive/include checksum: %s", rels(res))
	}
}

func rels(r *ScanResult) string {
	var s []string
	for _, e := range r.Entries {
		s = append(s, e.Rel)
	}
	return strings.Join(s, "|")
}

func TestGlob(t *testing.T) {
	cases := []struct {
		p, s string
		ok   bool
	}{
		{"*.txt", "a.txt", true}, {"*.txt", "a/b.txt", false}, {"**/*.txt", "a/b.txt", true},
		{"**/*.txt", "b.txt", true}, {"a/**", "a/b/c", true}, {"a/*", "a/b/c", false},
		{"?.txt", "ab.txt", false}, {"?.txt", "a.txt", true}, {"docs/*.md", "docs/x.md", true},
	}
	for _, c := range cases {
		if MatchGlob(c.p, c.s) != c.ok {
			t.Errorf("MatchGlob(%q,%q) != %v", c.p, c.s, c.ok)
		}
	}
}

func TestScanCancellation(t *testing.T) {
	root := t.TempDir()
	for i := 0; i < 50; i++ {
		write(t, filepath.Join(root, "d", strings.Repeat("x", i%5+1), "f"+string(rune('a'+i%26))), "x")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := Scan(ctx, root, ScanOptions{Recursive: true}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation: %v", err)
	}
}
