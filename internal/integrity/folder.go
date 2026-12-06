package integrity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
	"github.com/KnightChaser/hashlab/internal/jobs"
	"github.com/KnightChaser/hashlab/internal/manifest"
)

// Output modes.
const (
	ModeConsolidated = "consolidated"
	ModeSidecar      = "sidecar"
	ModeBoth         = "both"
	ModeReport       = "report"
)

// FolderScan is the retained state of a completed scan job.
type FolderScan struct {
	Req       dto.FolderScanRequest
	Root      string
	FinalRoot string
	DestDir   string
	Algs      []hashing.Algorithm
	Entries   []filesystem.Entry
	Skipped   []filesystem.Skip
	Errors    int64
	Outputs   []dto.PlannedOutput // all planned outputs
	Plan      dto.ScanPlan
}

func wantsConsolidated(m string) bool { return m == ModeConsolidated || m == ModeBoth }
func wantsSidecar(m string) bool      { return m == ModeSidecar || m == ModeBoth }

// ScanOptionsFor builds filesystem options from a request.
func ScanOptionsFor(req dto.FolderScanRequest, always func(string) bool) filesystem.ScanOptions {
	return filesystem.ScanOptions{
		Recursive: req.Recursive, IncludeGlobs: req.IncludeGlobs, ExcludeGlobs: req.ExcludeGlobs,
		IncludeExtensions: req.IncludeExtensions, ExcludeExtensions: req.ExcludeExtensions,
		ExcludeHidden: req.ExcludeHidden, ExcludeSystem: req.ExcludeSystem,
		IncludeChecksumFiles: req.IncludeChecksumFiles,
		ChecksumSuffixes:     manifest.ChecksumSuffixes(), ChecksumNames: manifest.ChecksumNames(),
		AlwaysExclude: always,
	}
}

// StartFolderScan enumerates a root and plans outputs. Nothing is written.
func StartFolderScan(m *jobs.Manager, req dto.FolderScanRequest) (*jobs.Job, error) {
	algs, err := hashing.Resolve(req.Algorithms)
	if err != nil {
		return nil, err
	}
	switch req.OutputMode {
	case ModeConsolidated, ModeSidecar, ModeBoth, ModeReport:
	default:
		return nil, fmt.Errorf("unknown output mode %q", req.OutputMode)
	}
	return m.Start("folder-scan", "Scan "+filepath.Base(req.Root), true, func(ctx context.Context, j *jobs.Job) error {
		j.SetState(jobs.Scanning)
		j.Update(func(p *jobs.Progress) { p.Phase = "scanning" })
		finalRoot, err := filesystem.ResolveRoot(req.Root)
		if err != nil {
			return fmt.Errorf("root folder: %v", ErrText(err))
		}
		destDir := req.Root
		if req.DestDir != "" {
			destDir = req.DestDir
		}
		destInside := false
		var consolidated []string // absolute
		consolidatedRel := map[string]bool{}
		if wantsConsolidated(req.OutputMode) {
			finalDest, err := filesystem.ResolveRoot(destDir)
			if err != nil {
				return fmt.Errorf("destination folder: %v", ErrText(err))
			}
			rel, relErr := filepath.Rel(finalRoot, finalDest)
			destInside = relErr == nil && rel != ".." && !strings.HasPrefix(rel, `..\`)
			for _, a := range algs {
				name := manifest.ConsolidatedName(a)
				consolidated = append(consolidated, filepath.Join(destDir, name))
				if destInside {
					r := filepath.ToSlash(filepath.Join(rel, name))
					consolidatedRel[filesystem.FoldKey(r)] = true
				}
			}
		}
		opts := ScanOptionsFor(req, func(r string) bool { return consolidatedRel[r] })
		res, err := filesystem.Scan(ctx, req.Root, opts, func(files, bytes int64) {
			j.Update(func(p *jobs.Progress) { p.FilesDone, p.BytesDone = files, bytes })
		})
		if err != nil {
			return err
		}
		entries := res.Entries
		skipped := res.Skipped
		if wantsSidecar(req.OutputMode) {
			// Exclude planned sidecars from inputs until stable (no nesting / self-hashing).
			for {
				planned := map[string]bool{}
				for _, e := range entries {
					for _, a := range algs {
						planned[filesystem.FoldKey(e.Rel+"."+a.ID)] = true
					}
				}
				var keep []filesystem.Entry
				for _, e := range entries {
					if planned[filesystem.FoldKey(e.Rel)] {
						skipped = append(skipped, filesystem.Skip{Rel: e.Rel, Reason: filesystem.ReasonOutput})
						continue
					}
					keep = append(keep, e)
				}
				if len(keep) == len(entries) {
					break
				}
				entries = keep
			}
			sort.SliceStable(skipped, func(a, b int) bool { return skipped[a].Rel < skipped[b].Rel })
		}
		var total int64
		for _, e := range entries {
			total += e.Size
		}
		fs := &FolderScan{Req: req, Root: req.Root, FinalRoot: finalRoot, DestDir: destDir, Algs: algs, Entries: entries, Skipped: skipped, Errors: res.Errors}
		var outputs []dto.PlannedOutput
		for _, p := range consolidated {
			outputs = append(outputs, plannedOutput(p, "manifest"))
		}
		if wantsSidecar(req.OutputMode) {
			for i, e := range entries {
				for _, a := range algs {
					outputs = append(outputs, plannedOutput(filesystem.RelJoin(req.Root, e.Rel)+"."+a.ID, "sidecar"))
				}
				if i%512 == 0 && ctx.Err() != nil {
					return ctx.Err()
				}
			}
		}
		fs.Outputs = outputs
		plan := dto.ScanPlan{
			Root: req.Root, DestDir: destDir, DestInsideRoot: destInside, Files: len(entries), TotalBytes: i64(total),
			Directories: res.Dirs, SkippedCount: len(skipped), SkipReasons: map[string]int{}, ScanErrors: int(res.Errors),
			OutputMode: req.OutputMode, OutputCount: len(outputs), OutputsPreview: []dto.PlannedOutput{}, Conflicts: []dto.PlannedOutput{},
		}
		for _, a := range algs {
			plan.Algorithms = append(plan.Algorithms, a.ID)
		}
		for _, s := range skipped {
			plan.SkipReasons[s.Reason]++
		}
		for _, o := range outputs {
			if len(plan.OutputsPreview) < 200 {
				plan.OutputsPreview = append(plan.OutputsPreview, o)
			}
			if o.Exists || o.Error != "" {
				plan.ConflictCount++
				if len(plan.Conflicts) < 500 {
					plan.Conflicts = append(plan.Conflicts, o)
				}
				if o.Error != "" && plan.Blocked == "" {
					plan.Blocked = "an output path is a directory or link and cannot be replaced: " + o.Path
				}
			}
		}
		fs.Plan = plan
		j.SetData(fs)
		j.SetResult(plan)
		j.SetPager(func(off, lim int, filter string) ([]any, int) {
			var sel []filesystem.Skip
			for _, s := range skipped {
				if filter == "" || containsFold(s.Rel, filter) || containsFold(s.Reason, filter) {
					sel = append(sel, s)
				}
			}
			out := []any{}
			for k := off; k < len(sel) && k < off+lim; k++ {
				out = append(out, dto.SkippedItem{Rel: sel[k].Rel, Reason: sel[k].Reason, IsError: sel[k].IsError})
			}
			return out, len(sel)
		}, func() int { return len(skipped) })
		j.Update(func(p *jobs.Progress) {
			p.Phase, p.FilesDone, p.FilesTotal, p.BytesDone, p.BytesTotal = "scanned", int64(len(entries)), int64(len(entries)), total, total
			p.Counters["skipped"], p.Counters["scanErrors"], p.Counters["conflicts"] = int64(len(skipped)), res.Errors, int64(plan.ConflictCount)
		})
		if res.Errors > 0 {
			j.MarkErrors()
		}
		return nil
	})
}

func plannedOutput(p, kind string) dto.PlannedOutput {
	o := dto.PlannedOutput{Path: p, Kind: kind}
	if pm, err := filesystem.PathMeta(p); err == nil {
		o.Exists = true
		if pm.Attributes&(filesystem.AttrDir|filesystem.AttrReparse|filesystem.AttrDevice) != 0 {
			o.Error = "existing directory, link or device"
		}
	}
	return o
}

// FolderGen is the retained state of a generation job.
type FolderGen struct {
	mu     sync.Mutex
	Scan   *FolderScan
	rows   []dto.FolderRow
	sums   [][]hashing.Digest
	Result dto.FolderResult
}

// Rows returns a copy of rows.
func (g *FolderGen) Rows() []dto.FolderRow {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]dto.FolderRow(nil), g.rows...)
}

func (g *FolderGen) page(off, lim int, filter string) ([]any, int) {
	g.mu.Lock()
	defer g.mu.Unlock()
	var sel []int
	for i, r := range g.rows {
		if filter == "" || r.Status == filter || containsFold(r.Rel, filter) {
			sel = append(sel, i)
		}
	}
	out := []any{}
	for k := off; k < len(sel) && k < off+lim; k++ {
		out = append(out, g.rows[sel[k]])
	}
	return out, len(sel)
}

// StartFolderGenerate hashes a scanned plan and publishes outputs strictly:
// only when every file succeeded, nothing changed and the scan had no errors.
func StartFolderGenerate(m *jobs.Manager, fs *FolderScan, overwrite bool) (*jobs.Job, error) {
	if fs.Plan.Blocked != "" {
		return nil, errors.New(fs.Plan.Blocked)
	}
	if fs.Plan.ConflictCount > 0 && !overwrite {
		return nil, fmt.Errorf("%d planned output(s) already exist; approve overwrite or choose another destination", fs.Plan.ConflictCount)
	}
	g := &FolderGen{Scan: fs}
	n := len(fs.Entries)
	g.rows = make([]dto.FolderRow, n)
	g.sums = make([][]hashing.Digest, n)
	var total int64
	for i, e := range fs.Entries {
		g.rows[i] = dto.FolderRow{Index: i, Rel: e.Rel, Size: i64(e.Size), Status: StQueued, Digests: []dto.Digest{}}
		total += e.Size
	}
	workers := ClampWorkers(fs.Req.Workers)
	k := int64(len(fs.Algs))
	return m.Start("folder-generate", "Generate manifests for "+filepath.Base(fs.Root), true, func(ctx context.Context, j *jobs.Job) error {
		j.SetData(g)
		j.SetPager(g.page, func() int { return n })
		j.Update(func(p *jobs.Progress) { p.Phase, p.FilesTotal, p.BytesTotal = "hashing", int64(n), total })
		var physical, done, okN, failN, chN atomic.Int64
		idx := make(chan int)
		var wg sync.WaitGroup
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, hashing.DefaultBufferSize)
				for i := range idx {
					rel := fs.Entries[i].Rel
					g.mu.Lock()
					g.rows[i].Status = StHashing
					g.mu.Unlock()
					var out FileOutcome
					f, meta, err := filesystem.OpenWithinRoot(fs.Root, fs.FinalRoot, rel)
					if err != nil {
						out = FileOutcome{Status: StFailed, Err: err}
					} else {
						out = HashOpenFile(ctx, f, meta, filesystem.RelJoin(fs.Root, rel), fs.Algs, buf, func(d int64) {
							t := physical.Add(d)
							j.Update(func(p *jobs.Progress) { p.BytesDone, p.AlgBytes, p.Current = t, t*k, rel })
						})
					}
					g.mu.Lock()
					g.rows[i].Status = out.Status
					if out.Status == StOK {
						g.sums[i] = out.Digests
						g.rows[i].Digests = DigestDTOs(out.Digests)
					} else if out.Status != StCancelled {
						g.rows[i].Error = ErrText(out.Err)
					}
					g.mu.Unlock()
					switch out.Status {
					case StOK:
						okN.Add(1)
					case StChanged:
						chN.Add(1)
						j.MarkErrors()
					case StFailed:
						failN.Add(1)
						j.MarkErrors()
					}
					d := done.Add(1)
					j.Update(func(p *jobs.Progress) {
						p.FilesDone = d
						p.Counters["ok"], p.Counters["failed"], p.Counters["changed"] = okN.Load(), failN.Load(), chN.Load()
					})
				}
			}()
		}
	feed:
		for i := 0; i < n; i++ {
			select {
			case idx <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(idx)
		wg.Wait()

		res := dto.FolderResult{Files: n, OK: int(okN.Load()), Failed: int(failN.Load()), Changed: int(chN.Load())}
		res.Publish = dto.PublishReport{Committed: []string{}, Failed: []string{}}
		if ctx.Err() != nil {
			g.mu.Lock()
			for i := range g.rows {
				if g.rows[i].Status == StQueued || g.rows[i].Status == StHashing {
					g.rows[i].Status = StCancelled
					res.Cancelled++
				}
			}
			g.mu.Unlock()
			res.Publish.Reason = "Cancelled: nothing was published."
			g.setResult(j, res)
			return nil
		}
		switch {
		case fs.Req.OutputMode == ModeReport:
			res.Publish.Reason = "Report only: no files were written."
		case res.Failed > 0 || res.Changed > 0 || fs.Errors > 0:
			res.Publish.Reason = fmt.Sprintf("Strict publication withheld: %d failed, %d changed during read, %d scan error(s). No final manifest or sidecar was written. Use explicit partial export if needed.", res.Failed, res.Changed, fs.Errors)
		default:
			j.Update(func(p *jobs.Progress) { p.Phase = "publishing" })
			res.Publish = g.publish(overwrite)
			if len(res.Publish.Failed) > 0 {
				j.MarkErrors()
			}
		}
		g.setResult(j, res)
		return nil
	})
}

func (g *FolderGen) setResult(j *jobs.Job, r dto.FolderResult) {
	g.mu.Lock()
	g.Result = r
	g.mu.Unlock()
	j.SetResult(r)
}

func (g *FolderGen) publish(overwrite bool) dto.PublishReport {
	fs := g.Scan
	rep := dto.PublishReport{Committed: []string{}, Failed: []string{}}
	if wantsConsolidated(fs.Req.OutputMode) {
		for ai, a := range fs.Algs {
			dest := filepath.Join(fs.DestDir, manifest.ConsolidatedName(a))
			err := manifest.WriteAtomic(dest, overwrite, func(w io.Writer) error { return g.writeManifest(w, ai) })
			if err != nil {
				rep.Failed = append(rep.Failed, dest+": "+ErrText(err))
			} else {
				rep.Committed = append(rep.Committed, dest)
			}
		}
	}
	if wantsSidecar(fs.Req.OutputMode) {
		for i, e := range fs.Entries {
			src := filesystem.RelJoin(fs.Root, e.Rel)
			for ai, a := range fs.Algs {
				dest := src + "." + a.ID
				line := manifest.FormatLine(g.sums[i][ai].Hex(), filepath.Base(src))
				if err := manifest.WriteAtomic(dest, overwrite, func(w io.Writer) error { _, err := io.WriteString(w, line); return err }); err != nil {
					rep.Failed = append(rep.Failed, dest+": "+ErrText(err))
				} else {
					rep.Committed = append(rep.Committed, dest)
				}
			}
		}
	}
	rep.Count = len(rep.Committed)
	rep.Published = len(rep.Failed) == 0
	switch {
	case len(rep.Failed) == 0:
		rep.Reason = fmt.Sprintf("Published %d artifact(s).", rep.Count)
	case rep.Count > 0:
		rep.Reason = fmt.Sprintf("Publication incomplete: %d artifact(s) committed, %d failed. Multi-file publication is not a transaction; see the lists below.", rep.Count, len(rep.Failed))
	default:
		rep.Reason = "Publication failed; no artifact was committed."
	}
	return rep
}

// writeManifest writes successful entries for algorithm index ai in scan
// (ordinal path) order.
func (g *FolderGen) writeManifest(w io.Writer, ai int) error {
	for i, e := range g.Scan.Entries {
		if g.sums[i] == nil {
			continue
		}
		if _, err := io.WriteString(w, manifest.FormatLine(g.sums[i][ai].Hex(), e.Rel)); err != nil {
			return err
		}
	}
	return nil
}

// ExportPartial writes "<manifest>.partial" files containing only successful
// entries plus an error report into dir. Existing files are never replaced.
func ExportPartial(g *FolderGen, dir string) (dto.PublishReport, error) {
	rep := dto.PublishReport{Partial: true, Committed: []string{}, Failed: []string{}}
	for ai, a := range g.Scan.Algs {
		dest := filepath.Join(dir, manifest.ConsolidatedName(a)+manifest.PartialSuffix)
		if err := manifest.WriteAtomic(dest, false, func(w io.Writer) error { return g.writeManifest(w, ai) }); err != nil {
			rep.Failed = append(rep.Failed, dest+": "+ErrText(err))
		} else {
			rep.Committed = append(rep.Committed, dest)
		}
	}
	report := filepath.Join(dir, "HashLab-error-report.partial.txt")
	err := manifest.WriteAtomic(report, false, func(w io.Writer) error {
		fmt.Fprintf(w, "HashLab partial manifest error report\nRoot: %s\nPaths in the .partial manifests are relative to this root.\n\n", g.Scan.Root)
		for _, r := range g.Rows() {
			if r.Status != StOK {
				fmt.Fprintf(w, "%s\t%s\t%s\n", strings.ToUpper(r.Status), r.Rel, r.Error)
			}
		}
		for _, s := range g.Scan.Skipped {
			if s.IsError {
				fmt.Fprintf(w, "SCAN_ERROR\t%s\t%s\n", s.Rel, s.Reason)
			}
		}
		return nil
	})
	if err != nil {
		rep.Failed = append(rep.Failed, report+": "+ErrText(err))
	} else {
		rep.Committed = append(rep.Committed, report)
	}
	rep.Count = len(rep.Committed)
	rep.Published = len(rep.Failed) == 0
	rep.Reason = "Partial export: these files are explicitly marked .partial and are not complete manifests."
	return rep, nil
}
