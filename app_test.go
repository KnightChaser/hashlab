package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/jobs"
	"github.com/KnightChaser/hashlab/internal/storage"
)

func TestAppInfoAndAlgorithms(t *testing.T) {
	a := NewApp(nil, errors.New("boom"))
	info := a.GetAppInfo()
	if info.Version != Version {
		t.Fatalf("Version = %q, want %q", info.Version, Version)
	}
	if len(info.Warnings) == 0 || !strings.Contains(info.Warnings[0], "boom") {
		t.Fatalf("expected warning containing boom, got %v", info.Warnings)
	}

	algs := a.ListAlgorithms()
	if len(algs) != 16 {
		t.Fatalf("ListAlgorithms len = %d, want 16", len(algs))
	}
	seen := map[string]bool{}
	for _, al := range algs {
		seen[al.ID] = true
	}
	if !seen["sha256"] || !seen["blake3-256"] {
		t.Fatalf("missing expected algorithms in %v", seen)
	}
}

func TestAppHashAndVerifyText(t *testing.T) {
	a := NewApp(nil, nil)
	const wantABC = "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad"

	res := a.HashText(dto.TextHashRequest{
		RequestID:  42,
		Input:      "abc",
		Format:     "utf8",
		LineEnding: "",
		Algorithms: []string{"sha256"},
	})
	if !res.OK || res.RequestID != 42 || len(res.Digests) != 1 || res.Digests[0].Hex != wantABC {
		t.Fatalf("unexpected HashText result: %+v", res)
	}

	bad := a.HashText(dto.TextHashRequest{Input: "abc", Format: "utf8", Algorithms: []string{"no-such-alg"}})
	if bad.OK || bad.Error == "" {
		t.Fatalf("expected error for unknown algorithm, got %+v", bad)
	}

	match := a.VerifyText(dto.TextVerifyRequest{
		Input:      "abc",
		Format:     "utf8",
		LineEnding: "",
		Algorithm:  "sha256",
		Expected:   strings.ToUpper(wantABC),
	})
	if !match.Match || match.Error != "" {
		t.Fatalf("expected VerifyText match, got %+v", match)
	}

	mismatch := a.VerifyText(dto.TextVerifyRequest{
		Input:      "abc",
		Format:     "utf8",
		LineEnding: "",
		Algorithm:  "sha256",
		Expected:   strings.Repeat("0", 64),
	})
	if mismatch.Match {
		t.Fatalf("expected VerifyText mismatch, got %+v", mismatch)
	}

	cmp := a.CompareDigest("sha256", wantABC, wantABC)
	if !cmp.Match {
		t.Fatalf("expected CompareDigest match, got %+v", cmp)
	}
}

func TestAppPathGrantsEnforced(t *testing.T) {
	a := NewApp(nil, nil)
	defer a.jobs.Shutdown(2 * time.Second)

	p := filepath.Join(t.TempDir(), "sample.txt")
	if err := os.WriteFile(p, []byte("abc"), 0o600); err != nil {
		t.Fatal(err)
	}

	if _, err := a.StartFileJob(dto.FileJobRequest{Paths: []string{p}, Algorithms: []string{"sha256"}, Workers: 1}); !errors.Is(err, errNotGranted) {
		t.Fatalf("expected errNotGranted, got %v", err)
	}

	a.grantFile(p)
	ref, err := a.StartFileJob(dto.FileJobRequest{Paths: []string{p}, Algorithms: []string{"sha256"}, Workers: 1})
	if err != nil {
		t.Fatalf("StartFileJob failed: %v", err)
	}

	var snap jobs.Snapshot
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		snap, err = a.GetJobSnapshot(ref.JobID)
		if err != nil {
			t.Fatalf("GetJobSnapshot: %v", err)
		}
		if snap.State.Terminal() {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if snap.State != jobs.State("completed") {
		t.Fatalf("job state = %s, want completed (err=%s)", snap.State, snap.Error)
	}

	page, err := a.GetResultsPage(ref.JobID, 0, 10, "")
	if err != nil {
		t.Fatalf("GetResultsPage: %v", err)
	}
	if page.Total != 1 {
		t.Fatalf("GetResultsPage total = %d, want 1", page.Total)
	}
}

func TestAppAvalancheSingle(t *testing.T) {
	a := NewApp(nil, nil)
	res := a.AvalancheSingle(AvalancheSingleRequest{
		Mode:      "flip",
		Algorithm: "sha256",
		InputA:    "abc",
		FormatA:   "utf8",
		ByteIndex: 0,
		BitIndex:  0,
	})
	if !res.OK || res.Result.DigestBits != 256 || res.Result.Distance == 0 {
		t.Fatalf("unexpected AvalancheSingle result: %+v", res)
	}

	empty := a.AvalancheSingle(AvalancheSingleRequest{Mode: "flip", Algorithm: "sha256", InputA: "", FormatA: "utf8"})
	if empty.OK || empty.Error == "" {
		t.Fatalf("expected error for empty flip input, got %+v", empty)
	}
}

func TestAppSettingsAndHistory(t *testing.T) {
	nilApp := NewApp(nil, nil)
	if got := nilApp.GetSettings(); got.Settings.Theme != "dark" {
		t.Fatalf("nil store default theme = %q, want dark", got.Settings.Theme)
	}
	if got := nilApp.GetHistory(); len(got) != 0 {
		t.Fatalf("nil store history len = %d, want 0", len(got))
	}
	if _, err := nilApp.SaveSettings(storage.Defaults()); err == nil {
		t.Fatal("expected SaveSettings error on nil store")
	}
	if err := nilApp.DeleteHistoryEntry("x"); err == nil {
		t.Fatal("expected DeleteHistoryEntry error on nil store")
	}
	if err := nilApp.ClearHistory(); err == nil {
		t.Fatal("expected ClearHistory error on nil store")
	}

	store, err := storage.Open(t.TempDir(), false)
	if err != nil {
		t.Fatalf("storage.Open: %v", err)
	}
	a := NewApp(store, nil)
	info := a.GetSettings()
	if info.Settings.History.Enabled {
		t.Fatal("expected history disabled by default")
	}

	updated := info.Settings
	updated.Theme = "light"
	updated.History.Enabled = true
	saved, err := a.SaveSettings(updated)
	if err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if saved.Theme != "light" || !saved.History.Enabled {
		t.Fatalf("unexpected saved settings: %+v", saved)
	}
	if err := a.ClearHistory(); err != nil {
		t.Fatalf("ClearHistory: %v", err)
	}
}
