package integrity

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"golang.org/x/sys/windows"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/jobs"
)

const fixtureTree = "../../tests/fixtures/tree"
const fixtureExpected = "../../tests/fixtures/expected"

func copyTree(t *testing.T, src string) string {
	t.Helper()
	dst := filepath.Join(t.TempDir(), "Archive")
	err := filepath.Walk(src, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, _ := filepath.Rel(src, p)
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		return os.WriteFile(target, b, 0o644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return dst
}

func waitJob(t *testing.T, j *jobs.Job) {
	t.Helper()
	select {
	case <-j.Done():
	case <-time.After(30 * time.Second):
		t.Fatal("timeout")
	}
}

type snapshotFS map[string]string

func snapshot(t *testing.T, root string) snapshotFS {
	s := snapshotFS{}
	filepath.Walk(root, func(p string, info os.FileInfo, err error) error {
		if err == nil && !info.IsDir() {
			b, _ := os.ReadFile(p)
			s[p] = info.ModTime().String() + string(b)
		}
		return nil
	})
	return s
}

func scan(t *testing.T, m *jobs.Manager, req dto.FolderScanRequest) (*jobs.Job, *FolderScan) {
	t.Helper()
	j, err := StartFolderScan(m, req)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, j)
	if j.State() == jobs.Failed {
		t.Fatalf("scan failed: %s", j.Snapshot().Error)
	}
	return j, j.Data().(*FolderScan)
}

func generate(t *testing.T, m *jobs.Manager, fs *FolderScan, overwrite bool) *FolderGen {
	t.Helper()
	j, err := StartFolderGenerate(m, fs, overwrite)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, j)
	return j.Data().(*FolderGen)
}

func baseReq(root string) dto.FolderScanRequest {
	return dto.FolderScanRequest{Root: root, Recursive: true, Algorithms: []string{"sha256", "sha512"}, OutputMode: ModeConsolidated, Workers: 3}
}

func TestFolderManifestGoldenAndRerun(t *testing.T) {
	root := copyTree(t, fixtureTree)
	m := jobs.NewManager(nil, 20*time.Millisecond)
	sources := snapshot(t, root)
	_, fs := scan(t, m, baseReq(root))
	if fs.Plan.Files != 6 || fs.Plan.ConflictCount != 0 || fs.Plan.OutputCount != 2 {
		t.Fatalf("plan: %+v", fs.Plan)
	}
	// Scan writes nothing.
	if _, err := os.Stat(filepath.Join(root, "SHA256SUMS.sha256")); err == nil {
		t.Fatal("scan created output")
	}
	g := generate(t, m, fs, false)
	if !g.Result.Publish.Published || len(g.Result.Publish.Committed) != 2 {
		t.Fatalf("publish: %+v", g.Result.Publish)
	}
	for _, name := range []string{"SHA256SUMS.sha256", "SHA512SUMS.sha512"} {
		got, _ := os.ReadFile(filepath.Join(root, name))
		want, _ := os.ReadFile(filepath.Join(fixtureExpected, name))
		if !bytes.Equal(got, want) {
			t.Fatalf("%s differs from golden:\n%s\nwant:\n%s", name, got, want)
		}
	}
	for p, v := range sources {
		if snapshot(t, root)[p] != v {
			t.Fatalf("source modified: %s", p)
		}
	}
	// Rerun: outputs are excluded from inputs and reported as conflicts.
	_, fs2 := scan(t, m, baseReq(root))
	if fs2.Plan.Files != 6 || fs2.Plan.ConflictCount != 2 {
		t.Fatalf("rerun plan: files %d conflicts %d", fs2.Plan.Files, fs2.Plan.ConflictCount)
	}
	if _, err := StartFolderGenerate(m, fs2, false); err == nil {
		t.Fatal("overwrite without approval accepted")
	}
	g2 := generate(t, m, fs2, true)
	if !g2.Result.Publish.Published {
		t.Fatalf("rerun publish: %+v", g2.Result.Publish)
	}
	got, _ := os.ReadFile(filepath.Join(root, "SHA256SUMS.sha256"))
	want, _ := os.ReadFile(filepath.Join(fixtureExpected, "SHA256SUMS.sha256"))
	if !bytes.Equal(got, want) {
		t.Fatal("rerun not deterministic")
	}
}

func TestPowerShellGetFileHashCrossCheck(t *testing.T) {
	ps, err := exec.LookPath("powershell")
	if err != nil {
		t.Skip("PowerShell not available")
	}
	m := jobs.NewManager(nil, 20*time.Millisecond)
	root, _ := filepath.Abs(fixtureTree)
	paths := []string{filepath.Join(root, "sub", "abc.txt"), filepath.Join(root, "deep", "nested dir", "data.bin")}
	j, err := StartFileJob(m, dto.FileJobRequest{Paths: paths, Algorithms: []string{"sha256", "sha512"}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, j)
	for _, r := range j.Data().(*FileJob).Rows() {
		for _, alg := range []string{"SHA256", "SHA512"} {
			cmd := exec.Command(ps, "-NoProfile", "-Command", "(Get-FileHash -Algorithm "+alg+" -LiteralPath '"+r.Path+"').Hash")
			// A PSModulePath inherited from pwsh 7 breaks Windows PowerShell 5.1 module loading.
			for _, kv := range os.Environ() {
				if !strings.HasPrefix(strings.ToUpper(kv), "PSMODULEPATH=") {
					cmd.Env = append(cmd.Env, kv)
				}
			}
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("%v: %s", err, out)
			}
			want := strings.ToLower(strings.TrimSpace(string(out)))
			if got := digestFor(r.Digests, strings.ToLower(alg)); got != want {
				t.Errorf("%s %s: HashLab %s, Get-FileHash %s", r.Name, alg, got, want)
			}
		}
	}
}

func TestFileJobStatuses(t *testing.T) {
	dir := t.TempDir()
	ok := filepath.Join(dir, "공백 file.txt")
	os.WriteFile(ok, []byte("abc"), 0o644)
	empty := filepath.Join(dir, "zero")
	os.WriteFile(empty, nil, 0o644)
	missing := filepath.Join(dir, "missing.bin")
	m := jobs.NewManager(nil, 20*time.Millisecond)
	j, err := StartFileJob(m, dto.FileJobRequest{Paths: []string{ok, empty, missing, ok, strings.ToUpper(ok)}, Algorithms: []string{"sha256"}})
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, j)
	fj := j.Data().(*FileJob)
	rows := fj.Rows()
	if len(rows) != 3 || fj.Dups != 2 {
		t.Fatalf("dedupe: %d rows %d dups", len(rows), fj.Dups)
	}
	if rows[0].Status != StOK || rows[0].Digests[0].Hex != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad" {
		t.Fatalf("row0 %+v", rows[0])
	}
	if rows[1].Status != StOK || rows[1].Digests[0].Hex != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
		t.Fatalf("zero-byte %+v", rows[1])
	}
	if rows[2].Status != StFailed || len(rows[2].Digests) != 0 || rows[2].Error == "" {
		t.Fatalf("missing %+v", rows[2])
	}
	if j.State() != jobs.CompletedWithErrors {
		t.Fatalf("state %s", j.State())
	}
	// Sidecars: plan then write with confirmation semantics.
	plan, _ := PlanSidecars(fj, []string{"sha256"})
	if len(plan.Outputs) != 2 || plan.Conflicts != 0 {
		t.Fatalf("plan %+v", plan)
	}
	rep, _ := WriteSidecars(fj, []string{"sha256"}, false)
	if rep.Count != 2 {
		t.Fatalf("sidecars %+v", rep)
	}
	b, _ := os.ReadFile(ok + ".sha256")
	if string(b) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad *공백 file.txt\n" {
		t.Fatalf("sidecar content %q", b)
	}
	rep, _ = WriteSidecars(fj, []string{"sha256"}, false)
	if rep.Count != 0 || len(rep.Failed) != 2 {
		t.Fatal("existing sidecars overwritten without approval")
	}
}

func lockExclusive(t *testing.T, p string) func() {
	p16, _ := windows.UTF16PtrFromString(p)
	h, err := windows.CreateFile(p16, windows.GENERIC_READ, 0, nil, windows.OPEN_EXISTING, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return func() { windows.CloseHandle(h) }
}

func TestStrictPublicationAndPartialExport(t *testing.T) {
	root := copyTree(t, fixtureTree)
	m := jobs.NewManager(nil, 20*time.Millisecond)
	_, fs := scan(t, m, baseReq(root))
	unlock := lockExclusive(t, filepath.Join(root, "sub", "abc.txt"))
	g := generate(t, m, fs, false)
	unlock()
	if g.Result.Failed != 1 || g.Result.Publish.Published || len(g.Result.Publish.Committed) != 0 {
		t.Fatalf("strict: %+v", g.Result)
	}
	if _, err := os.Stat(filepath.Join(root, "SHA256SUMS.sha256")); err == nil {
		t.Fatal("manifest published despite failure")
	}
	var locked dto.FolderRow
	for _, r := range g.Rows() {
		if r.Rel == "sub/abc.txt" {
			locked = r
		}
	}
	if !strings.Contains(locked.Error, "locked") {
		t.Fatalf("locked file error: %q", locked.Error)
	}
	out := t.TempDir()
	rep, _ := ExportPartial(g, out)
	if !rep.Published || len(rep.Committed) != 3 {
		t.Fatalf("partial: %+v", rep)
	}
	b, _ := os.ReadFile(filepath.Join(out, "SHA256SUMS.sha256.partial"))
	if strings.Contains(string(b), "abc.txt") || strings.Count(string(b), "\n") != 5 {
		t.Fatalf("partial content: %s", b)
	}
}

func TestSidecarModeNoNesting(t *testing.T) {
	root := copyTree(t, fixtureTree)
	m := jobs.NewManager(nil, 20*time.Millisecond)
	req := baseReq(root)
	req.OutputMode = ModeSidecar
	req.Algorithms = []string{"sha256"}
	_, fs := scan(t, m, req)
	if fs.Plan.OutputCount != 6 {
		t.Fatalf("outputs %d", fs.Plan.OutputCount)
	}
	g := generate(t, m, fs, false)
	if g.Result.Publish.Count != 6 {
		t.Fatalf("%+v", g.Result.Publish)
	}
	b, _ := os.ReadFile(filepath.Join(root, "sub", "abc.txt.sha256"))
	if string(b) != "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad *abc.txt\n" {
		t.Fatalf("sidecar %q", b)
	}
	// Rerun including checksum files explicitly: sidecars still excluded as planned outputs.
	req.IncludeChecksumFiles = true
	_, fs2 := scan(t, m, req)
	if fs2.Plan.Files != 6 || fs2.Plan.ConflictCount != 6 {
		t.Fatalf("rerun files %d conflicts %d", fs2.Plan.Files, fs2.Plan.ConflictCount)
	}
}

func verify(t *testing.T, m *jobs.Manager, root string, extra bool, specs ...dto.ManifestSpec) *VerifyJob {
	t.Helper()
	j, err := StartVerifyManifests(m, specs, root, extra)
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, j)
	if j.State() == jobs.Failed {
		t.Fatalf("verify failed: %s", j.Snapshot().Error)
	}
	return j.Data().(*VerifyJob)
}

func TestVerifyManifests(t *testing.T) {
	root := copyTree(t, fixtureTree)
	m := jobs.NewManager(nil, 20*time.Millisecond)
	s256 := dto.ManifestSpec{Path: filepath.Join(root, "SHA256SUMS.sha256"), Algorithm: "sha256"}
	s512 := dto.ManifestSpec{Path: filepath.Join(root, "SHA512SUMS.sha512"), Algorithm: "sha512"}
	for _, n := range []string{"SHA256SUMS.sha256", "SHA512SUMS.sha512"} {
		b, _ := os.ReadFile(filepath.Join(fixtureExpected, n))
		os.WriteFile(filepath.Join(root, n), b, 0o644)
	}
	v := verify(t, m, root, true, s256, s512)
	if v.Result.Aggregate != "PASS" || v.Result.Counts[VMatch] != 12 || v.Result.Counts[VExtra] != 0 {
		t.Fatalf("pass: %+v", v.Result)
	}
	before := snapshot(t, root)
	// Tamper, delete, add extra, add malicious line.
	os.WriteFile(filepath.Join(root, "sub", "abc.txt"), []byte("abd"), 0o644)
	os.Remove(filepath.Join(root, "empty.txt"))
	os.WriteFile(filepath.Join(root, "new.txt"), []byte("x"), 0o644)
	f, _ := os.OpenFile(s256.Path, os.O_APPEND|os.O_WRONLY, 0)
	f.WriteString("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad *../outside.txt\n")
	f.Close()
	v = verify(t, m, root, true, s256, s512)
	c := v.Result.Counts
	if v.Result.Aggregate != "FAIL" || c[VMismatch] != 2 || c[VMissing] != 2 || c[VInvalid] != 1 || c[VExtra] != 1 || c[VMatch] != 8 {
		t.Fatalf("fail counts: %+v", v.Result)
	}
	// Verification never modifies files.
	after := snapshot(t, root)
	for p, val := range after {
		if b, ok := before[p]; ok && b != val && !strings.HasSuffix(p, "abc.txt") && !strings.HasSuffix(p, ".sha256") {
			t.Fatalf("file modified by verify: %s", p)
		}
	}
	// Empty manifest => EMPTY.
	emptyM := filepath.Join(root, "EMPTY.sha256")
	os.WriteFile(emptyM, nil, 0o644)
	v = verify(t, m, root, false, dto.ManifestSpec{Path: emptyM, Algorithm: "sha256"})
	if v.Result.Aggregate != "EMPTY" {
		t.Fatalf("empty: %+v", v.Result)
	}
}

func TestVerifyJunctionEscape(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "root")
	outside := filepath.Join(base, "outside")
	os.MkdirAll(root, 0o755)
	os.MkdirAll(outside, 0o755)
	os.WriteFile(filepath.Join(outside, "secret.txt"), []byte("abc"), 0o644)
	if out, err := exec.Command("cmd", "/c", "mklink", "/J", filepath.Join(root, "link"), outside).CombinedOutput(); err != nil {
		t.Skipf("junction unavailable: %s", out)
	}
	mf := filepath.Join(root, "SHA256SUMS.sha256")
	os.WriteFile(mf, []byte("ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad *link/secret.txt\n"), 0o644)
	m := jobs.NewManager(nil, 20*time.Millisecond)
	v := verify(t, m, root, false, dto.ManifestSpec{Path: mf, Algorithm: "sha256"})
	rows := v.Rows()
	if len(rows) != 1 || rows[0].Status != VSkipped || v.Result.Aggregate != "FAIL" {
		t.Fatalf("junction escape: %+v", rows)
	}
}

func TestVerifyFileAndCancel(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "a.txt")
	os.WriteFile(p, []byte("abc"), 0o644)
	m := jobs.NewManager(nil, 20*time.Millisecond)
	j, err := StartVerifyFile(m, p, "sha256", "BA7816BF8F01CFEA414140DE5DAE2223B00361A396177A9CB410FF61F20015AD")
	if err != nil {
		t.Fatal(err)
	}
	waitJob(t, j)
	if r := j.Data().(*VerifyJob).Result; r.Aggregate != "PASS" {
		t.Fatalf("%+v", r)
	}
	if _, err := StartVerifyFile(m, p, "", "abc"); err == nil {
		t.Fatal("missing algorithm accepted")
	}
	// Cancellation never yields PASS.
	big := filepath.Join(dir, "big.bin")
	os.WriteFile(big, make([]byte, 64<<20), 0o644)
	mf := filepath.Join(dir, "m.sha256")
	var lines strings.Builder
	for i := 0; i < 20; i++ {
		lines.WriteString("e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855 *big.bin\n")
		break
	}
	os.WriteFile(mf, []byte(lines.String()), 0o644)
	j, _ = StartVerifyManifests(m, []dto.ManifestSpec{{Path: mf, Algorithm: "sha256"}}, dir, false)
	m.Cancel(j.ID())
	waitJob(t, j)
	if r := j.Data().(*VerifyJob).Result; r.Aggregate != "CANCELLED" || j.State() != jobs.Cancelled {
		t.Fatalf("cancel: %+v %s", r, j.State())
	}
}

func TestInspectAndCompare(t *testing.T) {
	root, _ := filepath.Abs(fixtureExpected)
	info := InspectManifest(filepath.Join(root, "SHA256SUMS.sha256"))
	if len(info.Detected) != 1 || info.Detected[0].ID != "sha256" || info.FirstDigest != 64 || len(info.Candidates) != 6 {
		t.Fatalf("%+v", info)
	}
	r := VerifyBytes([]byte("abc"), "sha256", "ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0=")
	if !r.OK || !r.Match || r.ExpectedFormat != "base64" {
		t.Fatalf("%+v", r)
	}
	if r := VerifyBytes([]byte("abd"), "sha256", "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"); r.Match {
		t.Fatal("mismatch reported as match")
	}
}

func TestExportNeutralization(t *testing.T) {
	tb := Table{Headers: []string{"path", "digest"}, Rows: [][]string{{"=cmd|' /C calc'!A0", "ab"}, {"a,\"b\"", "-x"}}}
	b, _ := tb.Encode("csv", false)
	want := "path,digest\r\n'=cmd|' /C calc'!A0,ab\r\n\"a,\"\"b\"\"\",'-x\r\n"
	if string(b) != want {
		t.Fatalf("csv:\n%q\nwant\n%q", b, want)
	}
	raw, _ := tb.Encode("csv", true)
	if !strings.Contains(string(raw), "\r\n=cmd") {
		t.Fatal("raw mode altered cells")
	}
	tsv, _ := tb.Encode("tsv", false)
	if !strings.HasPrefix(string(tsv), "path\tdigest\r\n'=cmd") {
		t.Fatalf("tsv %q", tsv)
	}
	if _, err := tb.Encode("json", false); err != nil {
		t.Fatal(err)
	}
	_ = filesystem.TempPrefix
	_ = context.Background
}
