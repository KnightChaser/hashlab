package main

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/wailsapp/wails/v2/pkg/runtime"

	"github.com/KnightChaser/hashlab/internal/avalanche"
	"github.com/KnightChaser/hashlab/internal/benchmark"
	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
	"github.com/KnightChaser/hashlab/internal/integrity"
	"github.com/KnightChaser/hashlab/internal/jobs"
	"github.com/KnightChaser/hashlab/internal/manifest"
	"github.com/KnightChaser/hashlab/internal/storage"
)

// Version is the application version.
const Version = "1.0.0"

// App is the Wails-bound bridge. It only exposes typed, purpose-specific
// operations; paths are accepted only if they came from a native dialog or
// an OS file drop in this session (grants).
type App struct {
	ctx     context.Context
	jobs    *jobs.Manager
	store   *storage.Store
	storeEr string

	gmu        sync.Mutex
	grantFiles map[string]bool
	grantDirs  map[string]bool

	quitting bool
}

// NewApp creates the bridge.
func NewApp(store *storage.Store, storeErr error) *App {
	a := &App{store: store, grantFiles: map[string]bool{}, grantDirs: map[string]bool{}}
	if storeErr != nil {
		a.storeEr = storeErr.Error()
	}
	a.jobs = jobs.NewManager(a.emitJob, 150*time.Millisecond)
	a.jobs.OnFinish(a.recordHistory)
	return a
}

func (a *App) startup(ctx context.Context) {
	a.ctx = ctx
	runtime.OnFileDrop(ctx, a.onDrop)
}

func (a *App) emitJob(s jobs.Snapshot) {
	if a.ctx != nil {
		runtime.EventsEmit(a.ctx, "job", s)
	}
}

func (a *App) beforeClose(ctx context.Context) bool {
	if a.quitting || a.jobs.Active() == 0 {
		a.jobs.Shutdown(2 * time.Second)
		return false
	}
	res, err := runtime.MessageDialog(ctx, runtime.MessageDialogOptions{
		Type: runtime.QuestionDialog, Title: "HashLab — jobs running",
		Message:       fmt.Sprintf("%d job(s) are still running. Cancel them and quit? Nothing partial will be published.", a.jobs.Active()),
		Buttons:       []string{"Cancel jobs and quit", "Keep working"},
		DefaultButton: "Keep working", CancelButton: "Keep working",
	})
	if err != nil || (res != "Cancel jobs and quit" && res != "Yes") {
		return true
	}
	a.quitting = true
	a.jobs.Shutdown(3 * time.Second)
	return false
}

func (a *App) shutdown(context.Context) { a.jobs.Shutdown(2 * time.Second) }

// ---- grants ----

func key(p string) string {
	abs, err := filepath.Abs(p)
	if err != nil {
		abs = p
	}
	return filesystem.FoldKey(filepath.Clean(abs))
}

func (a *App) grantFile(p string) { a.gmu.Lock(); a.grantFiles[key(p)] = true; a.gmu.Unlock() }
func (a *App) grantDir(p string)  { a.gmu.Lock(); a.grantDirs[key(p)] = true; a.gmu.Unlock() }

var errNotGranted = errors.New("path was not selected through a dialog or drop in this session")

func (a *App) needFile(p string) error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	if p == "" || !a.grantFiles[key(p)] {
		return errNotGranted
	}
	return nil
}

func (a *App) needDir(p string) error {
	a.gmu.Lock()
	defer a.gmu.Unlock()
	if p == "" || !a.grantDirs[key(p)] {
		return errNotGranted
	}
	return nil
}

// DropEvent is emitted after an OS file drop.
type DropEvent struct {
	Files []string `json:"files"`
	Dirs  []string `json:"dirs"`
	Other int      `json:"other"`
}

func (a *App) onDrop(_, _ int, paths []string) {
	ev := DropEvent{Files: []string{}, Dirs: []string{}}
	for _, p := range paths {
		if _, err := filesystem.CheckLocalPath(p); err != nil {
			ev.Other++
			continue
		}
		pm, err := filesystem.PathMeta(p)
		switch {
		case err != nil || pm.Attributes&(filesystem.AttrReparse|filesystem.AttrDevice) != 0:
			ev.Other++
		case pm.Attributes&filesystem.AttrDir != 0:
			a.grantDir(p)
			ev.Dirs = append(ev.Dirs, p)
		default:
			a.grantFile(p)
			ev.Files = append(ev.Files, p)
		}
	}
	runtime.EventsEmit(a.ctx, "drop", ev)
}

// ---- info ----

// AppInfo describes the running application.
type AppInfo struct {
	Version   string   `json:"version"`
	DataDir   string   `json:"dataDir"`
	Portable  bool     `json:"portable"`
	Warnings  []string `json:"warnings"`
	GoVersion string   `json:"goVersion"`
	Schema    int      `json:"schema"`
}

// GetAppInfo returns version and storage information.
func (a *App) GetAppInfo() AppInfo {
	info := AppInfo{Version: Version, Warnings: []string{}, Schema: dto.SchemaVersion, GoVersion: benchmark.HostInfo().GoVersion}
	if a.storeEr != "" {
		info.Warnings = append(info.Warnings, "Settings storage unavailable: "+a.storeEr)
	}
	if a.store != nil {
		info.DataDir, info.Portable = a.store.Dir(), a.store.Portable()
		info.Warnings = append(info.Warnings, a.store.Warnings()...)
	}
	return info
}

// ListAlgorithms returns the registry in display order.
func (a *App) ListAlgorithms() []dto.Algorithm {
	var out []dto.Algorithm
	for _, al := range hashing.All() {
		out = append(out, integrity.AlgorithmDTO(al))
	}
	return out
}

// ---- text ----

// HashText hashes interactive input. Not recorded in history.
func (a *App) HashText(req dto.TextHashRequest) dto.TextHashResult {
	res := dto.TextHashResult{RequestID: req.RequestID, Digests: []dto.Digest{}}
	algs, err := hashing.Resolve(req.Algorithms)
	if err != nil {
		res.Error = err.Error()
		return res
	}
	data, st, err := hashing.DecodeInput(req.Input, req.Format, req.LineEnding)
	if err != nil {
		res.Error, res.TooLarge = err.Error(), errors.Is(err, hashing.ErrTooLarge)
		return res
	}
	t0 := time.Now()
	res.Digests = integrity.DigestDTOs(hashing.HashBytes(data, algs))
	res.ElapsedUs = time.Since(t0).Microseconds()
	res.OK = true
	res.Bytes = strconv.FormatInt(st.Bytes, 10)
	res.Bits = strconv.FormatInt(st.Bytes*8, 10)
	res.CodePoints, res.Lines, res.Encoding = st.CodePoints, st.Lines, st.Encoding
	return res
}

// VerifyText compares text-workspace bytes with an expected digest.
func (a *App) VerifyText(req dto.TextVerifyRequest) dto.CompareResult {
	data, _, err := hashing.DecodeInput(req.Input, req.Format, req.LineEnding)
	if err != nil {
		return dto.CompareResult{Error: err.Error()}
	}
	return integrity.VerifyBytes(data, req.Algorithm, req.Expected)
}

// CompareDigest compares an expected digest with a computed hex digest.
func (a *App) CompareDigest(algorithm, expected, actualHex string) dto.CompareResult {
	return integrity.CompareHex(algorithm, expected, actualHex)
}

// ---- dialogs ----

// SelectFiles opens a native multi-file dialog.
func (a *App) SelectFiles(title string) ([]string, error) {
	if title == "" {
		title = "Add files"
	}
	ps, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
	if err != nil {
		return nil, err
	}
	for _, p := range ps {
		a.grantFile(p)
	}
	if ps == nil {
		ps = []string{}
	}
	return ps, nil
}

// SelectFile opens a native single-file dialog.
func (a *App) SelectFile(title string) (string, error) {
	p, err := runtime.OpenFileDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
	if err == nil && p != "" {
		a.grantFile(p)
	}
	return p, err
}

// SelectFolder opens a native folder dialog.
func (a *App) SelectFolder(title string) (string, error) {
	p, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: title})
	if err == nil && p != "" {
		a.grantDir(p)
	}
	return p, err
}

// SelectManifests opens a dialog for checksum files and inspects them.
func (a *App) SelectManifests() ([]dto.ManifestInfo, error) {
	ps, err := runtime.OpenMultipleFilesDialog(a.ctx, runtime.OpenDialogOptions{
		Title: "Select checksum manifest(s) or sidecar(s)",
		Filters: []runtime.FileFilter{
			{DisplayName: "Checksum files", Pattern: "*.md5;*.sha1;*.sha224;*.sha256;*.sha384;*.sha512;*.sha512-224;*.sha512-256;*.sha3-224;*.sha3-256;*.sha3-384;*.sha3-512;*.blake2b-256;*.blake2b-512;*.blake2s-256;*.blake3-256;*SUMS;*.md5sum;*.sha1sum;*.sha256sum;*.sha512sum;*.partial"},
			{DisplayName: "All files", Pattern: "*.*"},
		},
	})
	if err != nil {
		return nil, err
	}
	out := []dto.ManifestInfo{}
	for _, p := range ps {
		a.grantFile(p)
		out = append(out, integrity.InspectManifest(p))
	}
	return out, nil
}

// InspectManifest inspects an already granted manifest (e.g. dropped).
func (a *App) InspectManifest(path string) (dto.ManifestInfo, error) {
	if err := a.needFile(path); err != nil {
		return dto.ManifestInfo{}, err
	}
	return integrity.InspectManifest(path), nil
}

// ---- jobs ----

func ref(j *jobs.Job, err error) (dto.JobRef, error) {
	if err != nil {
		return dto.JobRef{}, err
	}
	return dto.JobRef{JobID: j.ID()}, nil
}

// StartFileJob hashes granted files.
func (a *App) StartFileJob(req dto.FileJobRequest) (dto.JobRef, error) {
	for _, p := range req.Paths {
		if err := a.needFile(p); err != nil {
			return dto.JobRef{}, fmt.Errorf("%s: %w", filepath.Base(p), err)
		}
	}
	return ref(integrity.StartFileJob(a.jobs, req))
}

// StartFolderScan scans a granted root.
func (a *App) StartFolderScan(req dto.FolderScanRequest) (dto.JobRef, error) {
	if err := a.needDir(req.Root); err != nil {
		return dto.JobRef{}, err
	}
	if req.DestDir != "" {
		if err := a.needDir(req.DestDir); err != nil {
			return dto.JobRef{}, fmt.Errorf("destination: %w", err)
		}
	}
	return ref(integrity.StartFolderScan(a.jobs, req))
}

func (a *App) data(id string) (any, error) {
	j, err := a.jobs.Get(id)
	if err != nil {
		return nil, err
	}
	if !j.State().Terminal() {
		return nil, errors.New("job is still running")
	}
	d := j.Data()
	if d == nil {
		return nil, errors.New("job has no results")
	}
	return d, nil
}

// StartFolderGenerate hashes and publishes a completed scan plan.
func (a *App) StartFolderGenerate(req dto.FolderGenerateRequest) (dto.JobRef, error) {
	d, err := a.data(req.ScanJobID)
	if err != nil {
		return dto.JobRef{}, err
	}
	fs, ok := d.(*integrity.FolderScan)
	if !ok {
		return dto.JobRef{}, errors.New("not a folder scan job")
	}
	if j, _ := a.jobs.Get(req.ScanJobID); j.State() == jobs.Cancelled || j.State() == jobs.Failed {
		return dto.JobRef{}, errors.New("scan did not complete; scan again")
	}
	return ref(integrity.StartFolderGenerate(a.jobs, fs, req.OverwriteApproved))
}

// ExportPartial writes .partial manifests and an error report to a chosen folder.
func (a *App) ExportPartial(jobID string) (dto.PublishReport, error) {
	d, err := a.data(jobID)
	if err != nil {
		return dto.PublishReport{}, err
	}
	g, ok := d.(*integrity.FolderGen)
	if !ok {
		return dto.PublishReport{}, errors.New("not a generation job")
	}
	dir, err := runtime.OpenDirectoryDialog(a.ctx, runtime.OpenDialogOptions{Title: "Choose a folder for the .partial export", DefaultDirectory: g.Scan.DestDir})
	if err != nil || dir == "" {
		return dto.PublishReport{Reason: "Export cancelled."}, err
	}
	return integrity.ExportPartial(g, dir)
}

// StartVerify starts file or manifest verification.
func (a *App) StartVerify(req dto.VerifyRequest) (dto.JobRef, error) {
	switch req.Mode {
	case "file":
		if err := a.needFile(req.Path); err != nil {
			return dto.JobRef{}, err
		}
		return ref(integrity.StartVerifyFile(a.jobs, req.Path, req.Algorithm, req.Expected))
	case "manifest":
		for _, m := range req.Manifests {
			if err := a.needFile(m.Path); err != nil {
				return dto.JobRef{}, fmt.Errorf("%s: %w", filepath.Base(m.Path), err)
			}
		}
		if err := a.needDir(req.Root); err != nil {
			// A selected manifest's own folder is the implicit, visible default root.
			implicit := false
			for _, m := range req.Manifests {
				if key(filepath.Dir(m.Path)) == key(req.Root) {
					implicit = true
				}
			}
			if !implicit {
				return dto.JobRef{}, fmt.Errorf("root: %w", err)
			}
		}
		return ref(integrity.StartVerifyManifests(a.jobs, req.Manifests, req.Root, req.ReportExtra))
	}
	return dto.JobRef{}, fmt.Errorf("unknown verify mode %q", req.Mode)
}

// AvalancheSingleRequest configures a single experiment.
type AvalancheSingleRequest struct {
	Algorithm string `json:"algorithm"`
	Mode      string `json:"mode"` // flip | manual
	InputA    string `json:"inputA"`
	FormatA   string `json:"formatA"` // utf8 | hex
	InputB    string `json:"inputB"`
	FormatB   string `json:"formatB"`
	ByteIndex int    `json:"byteIndex"`
	BitIndex  int    `json:"bitIndex"`
}

// AvalancheSingleResult wraps the experiment result.
type AvalancheSingleResult struct {
	OK     bool             `json:"ok"`
	Error  string           `json:"error"`
	Result avalanche.Single `json:"result"`
}

// AvalancheSingle runs one comparison synchronously (bounded input).
func (a *App) AvalancheSingle(req AvalancheSingleRequest) AvalancheSingleResult {
	al, ok := hashing.Lookup(req.Algorithm)
	if !ok {
		return AvalancheSingleResult{Error: "choose an algorithm"}
	}
	in, _, err := hashing.DecodeInput(req.InputA, req.FormatA, hashing.LineEndingAsIs)
	if err != nil {
		return AvalancheSingleResult{Error: "original: " + err.Error()}
	}
	var other []byte
	if req.Mode == "manual" {
		other, _, err = hashing.DecodeInput(req.InputB, req.FormatB, hashing.LineEndingAsIs)
		if err != nil {
			return AvalancheSingleResult{Error: "comparison: " + err.Error()}
		}
	} else {
		other, err = avalanche.FlipBit(in, req.ByteIndex, req.BitIndex)
		if err != nil {
			return AvalancheSingleResult{Error: err.Error()}
		}
	}
	return AvalancheSingleResult{OK: true, Result: avalanche.Compare(al, in, other)}
}

// StartAvalancheBatch runs a batch experiment as a heavy job. An empty seed
// is replaced by a random one, which is reported in the result.
func (a *App) StartAvalancheBatch(p avalanche.BatchParams) (dto.JobRef, error) {
	if strings.TrimSpace(p.SeedText) == "" {
		var b [8]byte
		rand.Read(b[:])
		p.Seed = binary.LittleEndian.Uint64(b[:])
	} else {
		s, err := strconv.ParseUint(strings.TrimSpace(p.SeedText), 10, 64)
		if err != nil {
			return dto.JobRef{}, errors.New("seed must be a decimal integer 0–18446744073709551615")
		}
		p.Seed = s
	}
	p.SeedText = strconv.FormatUint(p.Seed, 10)
	if _, err := p.Validate(); err != nil {
		return dto.JobRef{}, err
	}
	return ref(a.jobs.Start("avalanche", fmt.Sprintf("Avalanche batch %s × %d", p.AlgorithmID, p.Trials), true, func(ctx context.Context, j *jobs.Job) error {
		j.Update(func(pr *jobs.Progress) { pr.Phase, pr.FilesTotal = "trials", int64(p.Trials) })
		res, err := avalanche.RunBatch(ctx, p, func(done int) {
			j.Update(func(pr *jobs.Progress) { pr.FilesDone = int64(done) })
		})
		if res != nil {
			j.SetData(res)
			j.SetResult(res)
		}
		return err
	}))
}

// BenchmarkRequest configures a benchmark.
type BenchmarkRequest struct {
	benchmark.Params
	FilePath string `json:"filePath"`
}

// StartBenchmark runs a benchmark job; refused while another heavy job runs.
func (a *App) StartBenchmark(req BenchmarkRequest) (dto.JobRef, error) {
	p := req.Params
	if p.Mode == benchmark.ModeFile {
		if err := a.needFile(req.FilePath); err != nil {
			return dto.JobRef{}, err
		}
		p.FilePath, p.FileName = req.FilePath, filepath.Base(req.FilePath)
	}
	if _, err := p.Validate(); err != nil {
		return dto.JobRef{}, err
	}
	return ref(a.jobs.Start("benchmark", "Benchmark ("+p.Mode+")", true, func(ctx context.Context, j *jobs.Job) error {
		res, err := benchmark.Runner{}.Run(ctx, p, func(pr benchmark.Progress) {
			j.Update(func(x *jobs.Progress) {
				x.Phase, x.Current, x.FilesDone, x.FilesTotal = pr.Phase, pr.Algorithm, int64(pr.Done), int64(pr.Total)
				x.Message = fmt.Sprintf("repeat %d", pr.Repeat)
			})
		})
		if res != nil {
			j.SetData(res)
			j.SetResult(res)
		}
		return err
	}))
}

// GetJobSnapshot returns the latest job state (snapshot recovery).
func (a *App) GetJobSnapshot(id string) (jobs.Snapshot, error) {
	j, err := a.jobs.Get(id)
	if err != nil {
		return jobs.Snapshot{}, err
	}
	return j.Snapshot(), nil
}

// ListJobs returns all jobs newest first.
func (a *App) ListJobs() []jobs.Snapshot { return a.jobs.List() }

// GetResultsPage returns paged result rows.
func (a *App) GetResultsPage(id string, offset, limit int, filter string) (dto.ResultsPage, error) {
	j, err := a.jobs.Get(id)
	if err != nil {
		return dto.ResultsPage{}, err
	}
	rows, total := j.Page(offset, limit, filter)
	return dto.ResultsPage{JobID: id, Offset: offset, Total: total, Rows: rows}, nil
}

// GetJobResult returns the job's summary result object (may be null).
func (a *App) GetJobResult(id string) (any, error) {
	j, err := a.jobs.Get(id)
	if err != nil {
		return nil, err
	}
	return j.Result(), nil
}

// CancelJob requests cancellation (idempotent).
func (a *App) CancelJob(id string) error { return a.jobs.Cancel(id) }

// ClearFinishedJobs removes finished jobs except those still shown.
func (a *App) ClearFinishedJobs(keep []string) int {
	k := map[string]bool{}
	for _, id := range keep {
		k[id] = true
	}
	return a.jobs.ClearFinished(k)
}

// PlanSidecars previews sidecars for a Files job.
func (a *App) PlanSidecars(jobID string, algorithms []string) (dto.SidecarPlan, error) {
	d, err := a.data(jobID)
	if err != nil {
		return dto.SidecarPlan{}, err
	}
	fj, ok := d.(*integrity.FileJob)
	if !ok {
		return dto.SidecarPlan{}, errors.New("not a files job")
	}
	return integrity.PlanSidecars(fj, algorithms)
}

// WriteSidecars writes confirmed sidecars for a Files job.
func (a *App) WriteSidecars(jobID string, algorithms []string, overwrite bool) (dto.PublishReport, error) {
	d, err := a.data(jobID)
	if err != nil {
		return dto.PublishReport{}, err
	}
	fj, ok := d.(*integrity.FileJob)
	if !ok {
		return dto.PublishReport{}, errors.New("not a files job")
	}
	return integrity.WriteSidecars(fj, algorithms, overwrite)
}

// ---- exports ----

// ExportRequest selects what to export.
type ExportRequest struct {
	JobID        string `json:"jobId"`
	Format       string `json:"format"` // csv | tsv | json
	Raw          bool   `json:"raw"`
	OnlyFailures bool   `json:"onlyFailures"`
}

func (a *App) saveDialog(name, format string, content []byte) (string, error) {
	filters := map[string]runtime.FileFilter{
		"csv": {DisplayName: "CSV (UTF-8)", Pattern: "*.csv"}, "tsv": {DisplayName: "TSV (UTF-8)", Pattern: "*.tsv"},
		"json": {DisplayName: "JSON", Pattern: "*.json"}, "txt": {DisplayName: "Text", Pattern: "*.txt"},
	}
	opts := runtime.SaveDialogOptions{Title: "Export", DefaultFilename: name + "." + format}
	if f, ok := filters[format]; ok {
		opts.Filters = []runtime.FileFilter{f}
	}
	p, err := runtime.SaveFileDialog(a.ctx, opts)
	if err != nil || p == "" {
		return "", err
	}
	if filepath.Ext(p) == "" {
		p += "." + format
	}
	// The native dialog already asked about replacing an existing file.
	err = manifest.WriteAtomic(p, true, func(w io.Writer) error { _, e := w.Write(content); return e })
	if err != nil {
		return "", err
	}
	return p, nil
}

func encodeJSON(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}

// ExportResults exports a job's results through a native save dialog.
// Returns the written path, or "" if the user cancelled.
func (a *App) ExportResults(req ExportRequest) (string, error) {
	d, err := a.data(req.JobID)
	if err != nil {
		return "", err
	}
	var content []byte
	name := "hashlab-export"
	switch v := d.(type) {
	case *integrity.FileJob:
		name = "hashlab-files"
		content, err = integrity.FilesTable(v).Encode(req.Format, req.Raw)
	case *integrity.FolderGen:
		name = "hashlab-folder-report"
		content, err = integrity.FolderTable(v).Encode(req.Format, req.Raw)
	case *integrity.VerifyJob:
		name = "hashlab-verify-report"
		content, err = integrity.VerifyTable(v, req.OnlyFailures).Encode(req.Format, req.Raw)
	case *avalanche.BatchResult:
		name = "hashlab-avalanche-" + v.Params.AlgorithmID
		content, err = avalancheExport(v, req.Format)
	case *benchmark.Result:
		name = "hashlab-benchmark-" + v.Params.Mode
		content, err = benchmarkExport(v, req.Format)
	default:
		return "", errors.New("this job has nothing to export")
	}
	if err != nil {
		return "", err
	}
	return a.saveDialog(name, req.Format, content)
}

func avalancheExport(r *avalanche.BatchResult, format string) ([]byte, error) {
	if format == "json" {
		return encodeJSON(map[string]any{"tool": "HashLab", "version": Version, "kind": "avalanche-batch", "result": r})
	}
	t := integrity.Table{Headers: []string{"distance", "observed", "expected_binomial"}}
	for k := range r.Histogram {
		t.Rows = append(t.Rows, []string{strconv.Itoa(k), strconv.FormatInt(r.Histogram[k], 10), strconv.FormatFloat(r.Expected[k], 'g', 10, 64)})
	}
	b, err := t.Encode(format, false)
	if err != nil {
		return nil, err
	}
	sd := "undefined"
	if r.SD != nil {
		sd = strconv.FormatFloat(*r.SD, 'g', 10, 64)
	}
	head := fmt.Sprintf("# HashLab avalanche batch; algorithm=%s; mode=%s; input_len=%d; trials_requested=%d; completed=%d; partial=%v; seed=%s; prng=%s; mean=%g; sd=%s; min=%d; max=%d\r\n",
		r.Params.AlgorithmID, r.Params.Mode, r.Params.InputLen, r.Requested, r.Completed, r.Partial, r.Params.SeedText, avalanche.PRNGMethod, r.Mean, sd, r.Min, r.Max)
	return append([]byte(head), b...), nil
}

func benchmarkExport(r *benchmark.Result, format string) ([]byte, error) {
	if format == "json" {
		return encodeJSON(map[string]any{"tool": "HashLab", "version": Version, "kind": "benchmark", "result": r})
	}
	t := integrity.Table{Headers: []string{"algorithm", "repeat", "position", "bytes", "ops", "elapsed_ns", "bytes_per_second", "ns_per_op"}}
	for _, s := range r.Samples {
		t.Rows = append(t.Rows, []string{s.AlgorithmID, strconv.Itoa(s.Repeat), strconv.Itoa(s.Position), strconv.FormatInt(s.Bytes, 10), strconv.FormatInt(s.Ops, 10),
			strconv.FormatInt(s.ElapsedNs, 10), strconv.FormatFloat(s.BytesPerSec, 'f', 1, 64), strconv.FormatFloat(s.NsPerOp, 'f', 2, 64)})
	}
	b, err := t.Encode(format, false)
	if err != nil {
		return nil, err
	}
	p := r.Params
	head := fmt.Sprintf("# HashLab benchmark; mode=%s; block=%d; message=%d; duration_s=%g; repeats=%d; file=%s; combined=%v; cpu=%s; go=%s; partial=%v\r\n",
		p.Mode, p.BlockSize, p.MessageSize, p.DurationSec, p.Repeats, p.FileName, p.Combined, r.Host.CPU, r.Host.GoVersion, r.Partial)
	return append([]byte(head), b...), nil
}

// ExportTextDigests recomputes and exports text-workspace digests.
func (a *App) ExportTextDigests(req dto.TextHashRequest, format string, upper, base64 bool) (string, error) {
	res := a.HashText(req)
	if !res.OK {
		return "", errors.New(res.Error)
	}
	if format == "json" {
		b, err := encodeJSON(map[string]any{"tool": "HashLab", "version": Version, "kind": "text-digests", "bytes": res.Bytes, "encoding": res.Encoding, "lineEnding": req.LineEnding, "digests": res.Digests})
		if err != nil {
			return "", err
		}
		return a.saveDialog("hashlab-digests", "json", b)
	}
	return a.saveDialog("hashlab-digests", "txt", []byte(integrity.DigestsText(res.Digests, upper, base64)))
}

// ExportAvalancheSingle exports a single experiment as JSON.
func (a *App) ExportAvalancheSingle(req AvalancheSingleRequest) (string, error) {
	r := a.AvalancheSingle(req)
	if !r.OK {
		return "", errors.New(r.Error)
	}
	b, err := encodeJSON(map[string]any{"tool": "HashLab", "version": Version, "kind": "avalanche-single", "mode": req.Mode, "byteIndex": req.ByteIndex, "bitIndex": req.BitIndex, "bitOrder": "bit 0 = least significant bit", "result": r.Result})
	if err != nil {
		return "", err
	}
	return a.saveDialog("hashlab-avalanche-single", "json", b)
}

// ---- settings & history ----

func (a *App) needStore() error {
	if a.store == nil {
		return errors.New("settings storage is unavailable")
	}
	return nil
}

// SettingsInfo bundles settings and allowed options.
type SettingsInfo struct {
	Settings    storage.Settings `json:"settings"`
	Defaults    storage.Settings `json:"defaults"`
	UIFonts     []string         `json:"uiFonts"`
	DigestFonts []string         `json:"digestFonts"`
}

// GetSettings returns current settings.
func (a *App) GetSettings() SettingsInfo {
	s := storage.Defaults()
	if a.store != nil {
		s = a.store.Settings()
	}
	return SettingsInfo{Settings: s, Defaults: storage.Defaults(), UIFonts: storage.UIFonts, DigestFonts: storage.DigestFonts}
}

// SaveSettings validates and persists settings.
func (a *App) SaveSettings(s storage.Settings) (storage.Settings, error) {
	if err := a.needStore(); err != nil {
		return s.Normalize(), err
	}
	return a.store.SaveSettings(s)
}

// GetHistory returns history entries newest first.
func (a *App) GetHistory() []storage.Entry {
	if a.store == nil {
		return []storage.Entry{}
	}
	h := a.store.History()
	if h == nil {
		h = []storage.Entry{}
	}
	return h
}

// DeleteHistoryEntry removes one entry.
func (a *App) DeleteHistoryEntry(id string) error {
	if err := a.needStore(); err != nil {
		return err
	}
	return a.store.DeleteHistory(id)
}

// ClearHistory removes all entries after UI confirmation.
func (a *App) ClearHistory() error {
	if err := a.needStore(); err != nil {
		return err
	}
	return a.store.ClearHistory()
}

// ExportHistory saves history as JSON through a native dialog.
func (a *App) ExportHistory() (string, error) {
	if err := a.needStore(); err != nil {
		return "", err
	}
	b, err := a.store.ExportHistory()
	if err != nil {
		return "", err
	}
	return a.saveDialog("hashlab-history", "json", b)
}

func (a *App) recordHistory(j *jobs.Job, s jobs.Snapshot) {
	if a.store == nil {
		return
	}
	op := s.Kind
	if op == "folder-scan" {
		return
	}
	e := storage.Entry{Operation: op, Timestamp: s.StartedAt, DurationMs: s.ElapsedMs, Outcome: string(s.State), Counts: map[string]int64{}}
	for k, v := range s.Counters {
		e.Counts[k] = v
	}
	if s.FilesTotal >= 0 {
		e.Counts["items"] = s.FilesTotal
	}
	switch d := j.Data().(type) {
	case *integrity.FileJob:
		for _, al := range d.Algs {
			e.Algorithms = append(e.Algorithms, al.ID)
		}
		for _, r := range d.Rows() {
			e.Names = append(e.Names, r.Name)
			for _, dg := range r.Digests {
				e.Digests = append(e.Digests, r.Name+" "+dg.AlgorithmID+":"+dg.Hex)
			}
		}
	case *integrity.FolderGen:
		for _, al := range d.Scan.Algs {
			e.Algorithms = append(e.Algorithms, al.ID)
		}
		e.Names = []string{filepath.Base(d.Scan.Root)}
	case *integrity.VerifyJob:
		seen := map[string]bool{}
		for _, r := range d.Rows() {
			if r.AlgorithmID != "" && !seen[r.AlgorithmID] {
				seen[r.AlgorithmID] = true
				e.Algorithms = append(e.Algorithms, r.AlgorithmID)
			}
		}
		e.Outcome += " / " + d.Result.Aggregate
	case *avalanche.BatchResult:
		e.Algorithms = []string{d.Params.AlgorithmID}
		e.Counts["trials"] = int64(d.Completed)
	case *benchmark.Result:
		e.Algorithms = d.Params.Algorithms
		if d.Params.FileName != "" {
			e.Names = []string{d.Params.FileName}
		}
	}
	a.store.Record(e)
}
