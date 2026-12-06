package integrity

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
	"github.com/KnightChaser/hashlab/internal/jobs"
	"github.com/KnightChaser/hashlab/internal/manifest"
)

// FileJob holds Files workspace state.
type FileJob struct {
	mu   sync.Mutex
	Algs []hashing.Algorithm
	rows []dto.FileRow
	Dups int
}

// Rows returns a copy of all rows.
func (fj *FileJob) Rows() []dto.FileRow {
	fj.mu.Lock()
	defer fj.mu.Unlock()
	return append([]dto.FileRow(nil), fj.rows...)
}

func (fj *FileJob) set(i int, fn func(r *dto.FileRow)) {
	fj.mu.Lock()
	fn(&fj.rows[i])
	fj.mu.Unlock()
}

func (fj *FileJob) page(offset, limit int, filter string) ([]any, int) {
	fj.mu.Lock()
	defer fj.mu.Unlock()
	var sel []int
	for i, r := range fj.rows {
		if filter == "" || containsFold(r.Name, filter) || containsFold(r.Path, filter) || r.Status == filter {
			sel = append(sel, i)
		}
	}
	out := []any{}
	for k := offset; k < len(sel) && k < offset+limit; k++ {
		out = append(out, fj.rows[sel[k]])
	}
	return out, len(sel)
}

// DedupePaths removes identical canonical paths (case-insensitive on
// Windows). Distinct hard links are intentionally not merged.
func DedupePaths(paths []string) ([]string, int) {
	seen := map[string]bool{}
	var out []string
	dups := 0
	for _, p := range paths {
		abs, err := filepath.Abs(p)
		if err != nil {
			abs = p
		}
		abs = filepath.Clean(abs)
		k := filesystem.FoldKey(abs)
		if seen[k] {
			dups++
			continue
		}
		seen[k] = true
		out = append(out, abs)
	}
	return out, dups
}

// StartFileJob hashes explicitly selected files with a bounded worker pool.
func StartFileJob(m *jobs.Manager, req dto.FileJobRequest) (*jobs.Job, error) {
	algs, err := hashing.Resolve(req.Algorithms)
	if err != nil {
		return nil, err
	}
	paths, dups := DedupePaths(req.Paths)
	if len(paths) == 0 {
		return nil, errors.New("no files selected")
	}
	fj := &FileJob{Algs: algs, Dups: dups}
	fj.rows = make([]dto.FileRow, len(paths))
	for i, p := range paths {
		fj.rows[i] = dto.FileRow{Index: i, Name: filepath.Base(p), Path: p, Size: "-1", Status: StQueued, BytesDone: "0", Digests: []dto.Digest{}}
	}
	workers := ClampWorkers(req.Workers)
	label := fmt.Sprintf("Hash %d file(s)", len(paths))
	return m.Start("files", label, true, func(ctx context.Context, j *jobs.Job) error {
		j.SetData(fj)
		j.SetPager(fj.page, func() int { return len(paths) })
		var total int64
		for i, p := range paths {
			if pm, err := filesystem.PathMeta(p); err == nil {
				total += pm.Size
				fj.set(i, func(r *dto.FileRow) { r.Size = i64(pm.Size) })
			}
		}
		k := int64(len(algs))
		j.Update(func(pr *jobs.Progress) {
			pr.Phase, pr.FilesTotal, pr.BytesTotal = "hashing", int64(len(paths)), total
			if dups > 0 {
				pr.Message = fmt.Sprintf("%d duplicate path(s) ignored", dups)
			}
		})
		var physical atomic.Int64
		idx := make(chan int)
		var wg sync.WaitGroup
		var done, okN, failN, chN atomic.Int64
		for w := 0; w < workers; w++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				buf := make([]byte, hashing.DefaultBufferSize)
				for i := range idx {
					hashOne(ctx, j, fj, i, algs, buf, &physical, k)
					done.Add(1)
					fj.mu.Lock()
					st := fj.rows[i].Status
					fj.mu.Unlock()
					switch st {
					case StOK:
						okN.Add(1)
					case StChanged:
						chN.Add(1)
						j.MarkErrors()
					case StFailed:
						failN.Add(1)
						j.MarkErrors()
					}
					j.Update(func(pr *jobs.Progress) {
						pr.FilesDone = done.Load()
						pr.Counters["ok"], pr.Counters["failed"], pr.Counters["changed"] = okN.Load(), failN.Load(), chN.Load()
					})
				}
			}()
		}
	feed:
		for i := range paths {
			select {
			case idx <- i:
			case <-ctx.Done():
				break feed
			}
		}
		close(idx)
		wg.Wait()
		if ctx.Err() != nil {
			fj.mu.Lock()
			for i := range fj.rows {
				if fj.rows[i].Status == StQueued || fj.rows[i].Status == StHashing {
					fj.rows[i].Status = StCancelled
					fj.rows[i].Digests = []dto.Digest{}
				}
			}
			fj.mu.Unlock()
		}
		return nil
	})
}

func hashOne(ctx context.Context, j *jobs.Job, fj *FileJob, i int, algs []hashing.Algorithm, buf []byte, physical *atomic.Int64, k int64) {
	fj.mu.Lock()
	path := fj.rows[i].Path
	fj.rows[i].Status = StHashing
	fj.mu.Unlock()
	start := time.Now()
	f, meta, err := filesystem.OpenRegular(path)
	if err != nil {
		fj.set(i, func(r *dto.FileRow) { r.Status, r.Error = StFailed, ErrText(err) })
		return
	}
	fj.set(i, func(r *dto.FileRow) { r.Size = i64(meta.Size) })
	var mine int64
	var lastUI time.Time
	out := HashOpenFile(ctx, f, meta, path, algs, buf, func(d int64) {
		mine += d
		total := physical.Add(d)
		if time.Since(lastUI) > 100*time.Millisecond {
			lastUI = time.Now()
			fj.set(i, func(r *dto.FileRow) { r.BytesDone = i64(mine) })
			j.Update(func(pr *jobs.Progress) { pr.BytesDone, pr.AlgBytes, pr.Current = total, total*k, filepath.Base(path) })
		}
	})
	total := physical.Load()
	j.Update(func(pr *jobs.Progress) { pr.BytesDone, pr.AlgBytes = total, total*k })
	el := time.Since(start)
	fj.set(i, func(r *dto.FileRow) {
		r.Status = out.Status
		r.BytesDone = i64(out.Bytes)
		r.ElapsedMs = el.Milliseconds()
		if s := el.Seconds(); s > 0 {
			r.RateBps = float64(out.Bytes) / s
		}
		if out.Status == StOK {
			r.Digests = DigestDTOs(out.Digests)
		} else {
			r.Digests = []dto.Digest{}
			if out.Status != StCancelled {
				r.Error = ErrText(out.Err)
			}
		}
	})
}

// PlanSidecars lists adjacent sidecar files for successful rows.
func PlanSidecars(fj *FileJob, algIDs []string) (dto.SidecarPlan, error) {
	algs, err := hashing.Resolve(algIDs)
	if err != nil {
		return dto.SidecarPlan{}, err
	}
	plan := dto.SidecarPlan{Outputs: []dto.PlannedOutput{}}
	for _, r := range fj.Rows() {
		if r.Status != StOK {
			plan.Skipped++
			continue
		}
		for _, a := range algs {
			if digestFor(r.Digests, a.ID) == "" {
				continue
			}
			p := r.Path + "." + a.ID
			_, statErr := os.Lstat(p)
			exists := statErr == nil
			if exists {
				plan.Conflicts++
			}
			plan.Outputs = append(plan.Outputs, dto.PlannedOutput{Path: p, Kind: "sidecar", Exists: exists})
		}
	}
	return plan, nil
}

func digestFor(ds []dto.Digest, id string) string {
	for _, d := range ds {
		if d.AlgorithmID == id {
			return d.Hex
		}
	}
	return ""
}

// WriteSidecars writes sidecars planned by PlanSidecars. Existing files are
// only replaced when overwrite is true. Source files are never modified.
func WriteSidecars(fj *FileJob, algIDs []string, overwrite bool) (dto.PublishReport, error) {
	algs, err := hashing.Resolve(algIDs)
	if err != nil {
		return dto.PublishReport{}, err
	}
	rep := dto.PublishReport{Committed: []string{}, Failed: []string{}}
	for _, r := range fj.Rows() {
		if r.Status != StOK {
			continue
		}
		for _, a := range algs {
			hx := digestFor(r.Digests, a.ID)
			if hx == "" {
				continue
			}
			dest := r.Path + "." + a.ID
			line := manifest.FormatLine(hx, filepath.Base(r.Path))
			err := manifest.WriteAtomic(dest, overwrite, func(w io.Writer) error { _, e := w.Write([]byte(line)); return e })
			if err != nil {
				rep.Failed = append(rep.Failed, dest+": "+ErrText(err))
			} else {
				rep.Committed = append(rep.Committed, dest)
			}
		}
	}
	rep.Count = len(rep.Committed)
	rep.Published = len(rep.Failed) == 0 && rep.Count > 0
	return rep, nil
}
