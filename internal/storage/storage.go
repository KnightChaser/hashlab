// Package storage persists settings and opt-in history as versioned JSON
// under %LOCALAPPDATA%\HashLab (or an explicit portable directory).
package storage

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
	"github.com/KnightChaser/hashlab/internal/manifest"
)

// SchemaVersion of persisted files.
const SchemaVersion = 1

// PortableMarker enables portable mode when present beside the executable.
const PortableMarker = "hashlab.portable"

// HistorySettings controls opt-in history.
type HistorySettings struct {
	Enabled        bool `json:"enabled"`
	Limit          int  `json:"limit"`
	StoreDigests   bool `json:"storeDigests"`
	StoreBasenames bool `json:"storeBasenames"`
}

// Settings are user preferences. They never contain input data or paths.
type Settings struct {
	SchemaVersion     int             `json:"schemaVersion"`
	Theme             string          `json:"theme"` // dark | light | system
	UIScale           int             `json:"uiScale"`
	UIFont            string          `json:"uiFont"`
	DigestFont        string          `json:"digestFont"`
	HexCase           string          `json:"hexCase"`      // lower | upper
	OutputFormat      string          `json:"outputFormat"` // hex | base64
	DefaultAlgorithms []string        `json:"defaultAlgorithms"`
	LiveHash          bool            `json:"liveHash"`
	DebounceMs        int             `json:"debounceMs"`
	Workers           int             `json:"workers"`
	RecursiveDefault  bool            `json:"recursiveDefault"`
	ExcludeHidden     bool            `json:"excludeHidden"`
	ReducedMotion     bool            `json:"reducedMotion"`
	History           HistorySettings `json:"history"`
}

// UIFonts and DigestFonts are the selectable locally available families.
var (
	UIFonts     = []string{"Segoe UI", "Segoe UI Variable", "Arial", "Tahoma"}
	DigestFonts = []string{"Cascadia Mono", "Consolas", "Courier New"}
)

// Defaults returns default settings.
func Defaults() Settings {
	return Settings{
		SchemaVersion: SchemaVersion, Theme: "dark", UIScale: 100, UIFont: "Segoe UI", DigestFont: "Cascadia Mono",
		HexCase: "lower", OutputFormat: "hex", DefaultAlgorithms: append([]string(nil), hashing.DefaultIDs...), LiveHash: true, DebounceMs: 180,
		Workers: 2, RecursiveDefault: true, History: HistorySettings{Enabled: false, Limit: 500},
	}
}

func oneOf(v string, opts []string, def string) string {
	for _, o := range opts {
		if v == o {
			return v
		}
	}
	return def
}

func clamp(v, lo, hi, def int) int {
	if v == 0 {
		return def
	}
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

// Normalize replaces invalid values with defaults or bounds.
func (s Settings) Normalize() Settings {
	d := Defaults()
	s.SchemaVersion = SchemaVersion
	s.Theme = oneOf(s.Theme, []string{"dark", "light", "system"}, d.Theme)
	s.UIScale = clamp(s.UIScale, 80, 200, d.UIScale)
	s.UIFont = oneOf(s.UIFont, UIFonts, d.UIFont)
	s.DigestFont = oneOf(s.DigestFont, DigestFonts, d.DigestFont)
	s.HexCase = oneOf(s.HexCase, []string{"lower", "upper"}, d.HexCase)
	s.OutputFormat = oneOf(s.OutputFormat, []string{"hex", "base64"}, d.OutputFormat)
	if algs, err := hashing.Resolve(s.DefaultAlgorithms); err == nil {
		s.DefaultAlgorithms = s.DefaultAlgorithms[:0:0]
		for _, a := range algs {
			s.DefaultAlgorithms = append(s.DefaultAlgorithms, a.ID)
		}
	} else {
		s.DefaultAlgorithms = d.DefaultAlgorithms
	}
	s.DebounceMs = clamp(s.DebounceMs, 150, 250, d.DebounceMs)
	s.Workers = clamp(s.Workers, 1, 8, d.Workers)
	s.History.Limit = clamp(s.History.Limit, 10, 10000, d.History.Limit)
	return s
}

// Entry is one history record. Raw input, absolute paths and expected
// digests are never stored. Digests and basenames are opt-in.
type Entry struct {
	ID         string           `json:"id"`
	Operation  string           `json:"operation"`
	Timestamp  string           `json:"timestamp"`
	Algorithms []string         `json:"algorithms"`
	Counts     map[string]int64 `json:"counts"`
	DurationMs int64            `json:"durationMs"`
	Outcome    string           `json:"outcome"`
	Digests    []string         `json:"digests,omitempty"`
	Names      []string         `json:"names,omitempty"`
}

type historyFile struct {
	SchemaVersion int     `json:"schemaVersion"`
	Entries       []Entry `json:"entries"`
}

type settingsFile = Settings

// Store owns the data directory.
type Store struct {
	mu       sync.Mutex
	dir      string
	portable bool
	settings Settings
	history  []Entry
	warnings []string
	nextID   int64
}

// ResolveDir picks the data directory. Portable mode requires an explicit
// flag or a marker file next to the executable.
func ResolveDir(portableFlag bool) (string, bool, error) {
	exe, _ := os.Executable()
	if portableFlag || (exe != "" && fileExists(filepath.Join(filepath.Dir(exe), PortableMarker))) {
		if exe == "" {
			return "", false, errors.New("cannot locate executable for portable mode")
		}
		return filepath.Join(filepath.Dir(exe), "HashLabData"), true, nil
	}
	base := os.Getenv("LOCALAPPDATA")
	if base == "" {
		d, err := os.UserCacheDir()
		if err != nil {
			return "", false, errors.New("LOCALAPPDATA is not set")
		}
		base = d
	}
	return filepath.Join(base, "HashLab"), false, nil
}

func fileExists(p string) bool { _, err := os.Stat(p); return err == nil }

// Open loads settings and history from dir, creating it if needed.
func Open(dir string, portable bool) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, fmt.Errorf("create data directory: %w", err)
	}
	s := &Store{dir: dir, portable: portable, settings: Defaults()}
	s.cleanStaleTemps()
	var sf settingsFile
	switch err := s.load("settings.json", &sf); {
	case err == nil:
		s.settings = sf.Normalize()
	case errors.Is(err, os.ErrNotExist):
	default:
		s.warnings = append(s.warnings, err.Error())
	}
	var hf historyFile
	switch err := s.load("history.json", &hf); {
	case err == nil:
		s.history = hf.Entries
	case errors.Is(err, os.ErrNotExist):
	default:
		s.warnings = append(s.warnings, err.Error())
	}
	s.nextID = time.Now().UnixNano()
	return s, nil
}

// load reads name into v. Corrupt files are renamed (preserved) and
// reported without exposing their contents.
func (s *Store) load(name string, v any) error {
	p := filepath.Join(s.dir, name)
	b, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(b))
	if err := dec.Decode(v); err != nil || dec.InputOffset() == 0 || dec.Decode(&struct{}{}) != io.EOF {
		bak := p + ".corrupt-" + time.Now().UTC().Format("20060102T150405Z")
		if rerr := os.Rename(p, bak); rerr != nil {
			return fmt.Errorf("%s is unreadable and could not be preserved; defaults are in use", name)
		}
		return fmt.Errorf("%s was not valid JSON; defaults are in use and the file was preserved as %s", name, filepath.Base(bak))
	}
	return nil
}

func (s *Store) save(name string, v any) error {
	b, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return err
	}
	b = append(b, '\n')
	return manifest.WriteAtomic(filepath.Join(s.dir, name), true, func(w io.Writer) error { _, err := w.Write(b); return err })
}

// cleanStaleTemps removes HashLab-owned temp files older than one hour,
// only inside the data directory.
func (s *Store) cleanStaleTemps() {
	ents, err := os.ReadDir(s.dir)
	if err != nil {
		return
	}
	for _, e := range ents {
		if e.IsDir() || !strings.HasPrefix(e.Name(), filesystem.TempPrefix) || !strings.HasSuffix(e.Name(), ".tmp") {
			continue
		}
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) > time.Hour {
			os.Remove(filepath.Join(s.dir, e.Name()))
		}
	}
}

// Dir returns the data directory.
func (s *Store) Dir() string { return s.dir }

// Portable reports portable mode.
func (s *Store) Portable() bool { return s.portable }

// Warnings returns startup warnings (e.g. corrupt files) once.
func (s *Store) Warnings() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	w := s.warnings
	s.warnings = nil
	return w
}

// Settings returns current settings.
func (s *Store) Settings() Settings {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.settings
}

// SaveSettings normalizes and persists settings atomically; unchanged
// settings are not rewritten.
func (s *Store) SaveSettings(in Settings) (Settings, error) {
	n := in.Normalize()
	s.mu.Lock()
	defer s.mu.Unlock()
	old, _ := json.Marshal(s.settings)
	nw, _ := json.Marshal(n)
	if bytes.Equal(old, nw) && fileExists(filepath.Join(s.dir, "settings.json")) {
		return n, nil
	}
	if err := s.save("settings.json", n); err != nil {
		return s.settings, err
	}
	s.settings = n
	if len(s.history) > n.History.Limit {
		s.history = s.history[len(s.history)-n.History.Limit:]
		s.saveHistoryLocked()
	}
	return n, nil
}

func (s *Store) saveHistoryLocked() error {
	return s.save("history.json", historyFile{SchemaVersion: SchemaVersion, Entries: s.history})
}

// Record appends an entry when history is enabled; optional fields are
// stripped unless their separate preferences are on.
func (s *Store) Record(e Entry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	hs := s.settings.History
	if !hs.Enabled {
		return
	}
	if !hs.StoreDigests {
		e.Digests = nil
	}
	if !hs.StoreBasenames {
		e.Names = nil
	}
	for i, n := range e.Names {
		e.Names[i] = filepath.Base(n)
	}
	s.nextID++
	e.ID = fmt.Sprintf("h%d", s.nextID)
	if e.Timestamp == "" {
		e.Timestamp = time.Now().UTC().Format(time.RFC3339)
	}
	s.history = append(s.history, e)
	if len(s.history) > hs.Limit {
		s.history = s.history[len(s.history)-hs.Limit:]
	}
	s.saveHistoryLocked()
}

// History returns entries newest first.
func (s *Store) History() []Entry {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]Entry, len(s.history))
	for i, e := range s.history {
		out[len(s.history)-1-i] = e
	}
	return out
}

// DeleteHistory removes one entry.
func (s *Store) DeleteHistory(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i, e := range s.history {
		if e.ID == id {
			s.history = append(s.history[:i], s.history[i+1:]...)
			return s.saveHistoryLocked()
		}
	}
	return errors.New("history entry not found")
}

// ClearHistory removes all entries (not a secure erase).
func (s *Store) ClearHistory() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.history = nil
	return s.saveHistoryLocked()
}

// ExportHistory renders history as indented JSON.
func (s *Store) ExportHistory() ([]byte, error) {
	b, err := json.MarshalIndent(historyFile{SchemaVersion: SchemaVersion, Entries: s.History()}, "", "  ")
	return append(b, '\n'), err
}
