package storage

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDefaultsAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	d := s.Settings()
	if d.Theme != "dark" || d.History.Enabled || d.History.Limit != 500 || strings.Join(d.DefaultAlgorithms, ",") != "sha256,sha512" || d.DebounceMs != 180 {
		t.Fatalf("defaults %+v", d)
	}
	d.Theme = "light"
	d.Workers = 99
	d.DebounceMs = 10
	d.DefaultAlgorithms = []string{"sha3-256", "sha3-256"}
	got, err := s.SaveSettings(d)
	if err != nil {
		t.Fatal(err)
	}
	if got.Workers != 8 || got.DebounceMs != 150 || strings.Join(got.DefaultAlgorithms, ",") != "sha3-256" {
		t.Fatalf("normalize %+v", got)
	}
	s2, _ := Open(dir, false)
	if s2.Settings().Theme != "light" {
		t.Fatal("settings not persisted")
	}
	got.UIFont = "<script>"
	got.DefaultAlgorithms = []string{"bogus"}
	n := got.Normalize()
	if n.UIFont != "Segoe UI" || strings.Join(n.DefaultAlgorithms, ",") != "sha256,sha512" {
		t.Fatal("invalid values not replaced")
	}
}

func TestCorruptFilePreserved(t *testing.T) {
	dir := t.TempDir()
	os.WriteFile(filepath.Join(dir, "settings.json"), []byte("{not json secret-content"), 0o644)
	s, err := Open(dir, false)
	if err != nil {
		t.Fatal(err)
	}
	w := s.Warnings()
	if len(w) != 1 || strings.Contains(w[0], "secret-content") || s.Settings().Theme != "dark" {
		t.Fatalf("warnings %v", w)
	}
	ents, _ := os.ReadDir(dir)
	found := false
	for _, e := range ents {
		if strings.HasPrefix(e.Name(), "settings.json.corrupt-") {
			found = true
		}
	}
	if !found {
		t.Fatal("corrupt file not preserved")
	}
}

func TestHistoryOptIn(t *testing.T) {
	dir := t.TempDir()
	s, _ := Open(dir, false)
	s.Record(Entry{Operation: "files"})
	if len(s.History()) != 0 {
		t.Fatal("history recorded while disabled")
	}
	if _, err := os.Stat(filepath.Join(dir, "history.json")); err == nil {
		t.Fatal("history file written while disabled")
	}
	st := s.Settings()
	st.History.Enabled = true
	st.History.Limit = 10
	s.SaveSettings(st)
	for i := 0; i < 12; i++ {
		s.Record(Entry{Operation: "files", Digests: []string{"ab"}, Names: []string{`C:\secret\dir\a.txt`}})
	}
	h := s.History()
	if len(h) != 10 || h[0].Digests != nil || h[0].Names != nil {
		t.Fatalf("limit/strip: %d %+v", len(h), h[0])
	}
	st.History.StoreBasenames = true
	s.SaveSettings(st)
	s.Record(Entry{Operation: "files", Names: []string{`C:\secret\dir\a.txt`}})
	h = s.History()
	if h[0].Names[0] != "a.txt" {
		t.Fatalf("absolute path stored: %v", h[0].Names)
	}
	if err := s.DeleteHistory(h[0].ID); err != nil || len(s.History()) != 9 {
		t.Fatal("delete")
	}
	s2, _ := Open(dir, false)
	if len(s2.History()) != 9 {
		t.Fatal("history not persisted")
	}
	s2.ClearHistory()
	if len(s2.History()) != 0 {
		t.Fatal("clear")
	}
	b, _ := os.ReadFile(filepath.Join(dir, "history.json"))
	if strings.Contains(string(b), "secret") {
		t.Fatal("absolute path persisted")
	}
}

func TestStaleTempCleanupScoped(t *testing.T) {
	dir := t.TempDir()
	old := filepath.Join(dir, ".hashlab-tmp-deadbeef.tmp")
	fresh := filepath.Join(dir, ".hashlab-tmp-cafe.tmp")
	other := filepath.Join(dir, "user.tmp")
	for _, p := range []string{old, fresh, other} {
		os.WriteFile(p, []byte("x"), 0o644)
	}
	past := time.Now().Add(-2 * time.Hour)
	os.Chtimes(old, past, past)
	os.Chtimes(other, past, past)
	Open(dir, false)
	if _, err := os.Stat(old); err == nil {
		t.Fatal("stale temp not removed")
	}
	if _, err := os.Stat(fresh); err != nil {
		t.Fatal("fresh temp removed")
	}
	if _, err := os.Stat(other); err != nil {
		t.Fatal("unrelated file removed")
	}
}
