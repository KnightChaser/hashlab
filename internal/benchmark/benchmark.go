// Package benchmark measures the actual hashing implementation on the
// current host: in-memory streaming throughput, short-message latency and
// file end-to-end throughput. Results are measurements, not rankings.
package benchmark

import (
	"context"
	"errors"
	"fmt"
	"math"
	"runtime"
	"runtime/debug"
	"sort"
	"strings"
	"time"

	"github.com/KnightChaser/hashlab/internal/filesystem"
	"github.com/KnightChaser/hashlab/internal/hashing"
)

// Modes.
const (
	ModeStreaming = "streaming"
	ModeLatency   = "latency"
	ModeFile      = "file"
)

// Allowed parameter values.
var (
	BlockSizes   = []int{4 << 10, 64 << 10, 1 << 20, 16 << 20}
	MessageSizes = []int{16, 64, 256, 1024, 4096}
)

// WarmUp is the unreported per-algorithm warm-up duration.
const WarmUp = 250 * time.Millisecond

// Clock returns monotonic elapsed time since an arbitrary origin.
type Clock func() time.Duration

// RealClock uses Go's monotonic clock.
func RealClock() Clock {
	t0 := time.Now()
	return func() time.Duration { return time.Since(t0) }
}

// Params configures a run.
type Params struct {
	Mode        string   `json:"mode"`
	Algorithms  []string `json:"algorithms"`
	BlockSize   int      `json:"blockSize"`   // streaming
	MessageSize int      `json:"messageSize"` // latency
	DurationSec float64  `json:"durationSec"` // per trial, 0.25–10
	Repeats     int      `json:"repeats"`     // 1–10
	FilePath    string   `json:"-"`
	FileName    string   `json:"fileName"` // basename only for exports
	Combined    bool     `json:"combined"` // file mode: all algorithms in one pass
	SkipWarmUp  bool     `json:"-"`        // tests only
}

// Validate normalizes and checks parameters.
func (p *Params) Validate() ([]hashing.Algorithm, error) {
	algs, err := hashing.Resolve(p.Algorithms)
	if err != nil {
		return nil, err
	}
	if p.Repeats < 1 || p.Repeats > 10 {
		return nil, errors.New("repeats must be 1–10")
	}
	switch p.Mode {
	case ModeStreaming:
		if !contains(BlockSizes, p.BlockSize) {
			return nil, errors.New("block size must be 4 KiB, 64 KiB, 1 MiB or 16 MiB")
		}
	case ModeLatency:
		if !contains(MessageSizes, p.MessageSize) {
			return nil, errors.New("message size must be 16, 64, 256, 1024 or 4096 bytes")
		}
	case ModeFile:
		if p.FilePath == "" {
			return nil, errors.New("select a file")
		}
	default:
		return nil, fmt.Errorf("unknown mode %q", p.Mode)
	}
	if p.Mode != ModeFile && (p.DurationSec < 0.25 || p.DurationSec > 10 || math.IsNaN(p.DurationSec)) {
		return nil, errors.New("trial duration must be 0.25–10 s")
	}
	return algs, nil
}

func contains(xs []int, v int) bool {
	for _, x := range xs {
		if x == v {
			return true
		}
	}
	return false
}

// Sample is one measured trial.
type Sample struct {
	AlgorithmID string  `json:"algorithmId"` // "combined" for combined file runs
	Repeat      int     `json:"repeat"`
	Position    int     `json:"position"` // position in that repeat's order
	Bytes       int64   `json:"bytes"`
	Ops         int64   `json:"ops"`
	ElapsedNs   int64   `json:"elapsedNs"`
	BytesPerSec float64 `json:"bytesPerSec"`
	NsPerOp     float64 `json:"nsPerOp"`
	Digest      string  `json:"digest,omitempty"`
}

// Summary aggregates samples of one algorithm.
type Summary struct {
	AlgorithmID string  `json:"algorithmId"`
	Name        string  `json:"name"`
	Samples     int     `json:"samples"`
	Median      float64 `json:"median"` // bytes/s (streaming, file) or ns/op (latency)
	Min         float64 `json:"min"`
	Max         float64 `json:"max"`
	Mean        float64 `json:"mean"`
	SD          float64 `json:"sd"` // sample SD; 0 when one sample
	Metric      string  `json:"metric"`
	HashesPerS  float64 `json:"hashesPerSec,omitempty"`
}

// Host describes the measurement environment.
type Host struct {
	CPU        string            `json:"cpu"`
	CPUSource  string            `json:"cpuSource"`
	OS         string            `json:"os"`
	Arch       string            `json:"arch"`
	LogicalCPU int               `json:"logicalCpus"`
	GoVersion  string            `json:"goVersion"`
	BuildMode  string            `json:"buildMode"`
	Libraries  map[string]string `json:"libraries"`
	Workers    int               `json:"workers"`
	Notes      []string          `json:"notes"`
}

// Result is a complete (or partial) run.
type Result struct {
	Params    Params     `json:"params"`
	Host      Host       `json:"host"`
	Orders    [][]string `json:"orders"`
	Samples   []Sample   `json:"samples"`
	Summaries []Summary  `json:"summaries"`
	Partial   bool       `json:"partial"`
	FileSize  int64      `json:"fileSize,omitempty"`
	StartedAt string     `json:"startedAt"`
}

// Progress is reported between bounded operations.
type Progress struct {
	Phase     string
	Algorithm string
	Repeat    int
	Done      int
	Total     int
}

// Median returns the middle value (mean of the middle pair for even counts).
func Median(xs []float64) float64 {
	if len(xs) == 0 {
		return 0
	}
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}

// Rate returns bytes/elapsed in B/s, or 0 for non-positive elapsed.
func Rate(bytes int64, elapsed time.Duration) float64 {
	if elapsed <= 0 {
		return 0
	}
	return float64(bytes) / elapsed.Seconds()
}

// Order returns the deterministic algorithm order for repeat r (rotation).
func Order(ids []string, r int) []string {
	n := len(ids)
	out := make([]string, n)
	for i := range ids {
		out[i] = ids[(i+r)%n]
	}
	return out
}

// Runner executes benchmarks with an injectable clock.
type Runner struct {
	Clock Clock
}

// buffer content is fixed and deterministic, generated outside timing.
func fillBuffer(n int) []byte {
	b := make([]byte, n)
	var x uint32 = 0x9E3779B9
	for i := range b {
		x ^= x << 13
		x ^= x >> 17
		x ^= x << 5
		b[i] = byte(x)
	}
	return b
}

var sink byte

// streamTrial writes buf repeatedly into a fresh hasher until d elapses,
// checking the clock every batch writes. Finalization is included.
func (r Runner) streamTrial(ctx context.Context, a hashing.Algorithm, buf []byte, d time.Duration) (int64, time.Duration, error) {
	batch := max(1, (4<<20)/len(buf))
	h := a.New()
	start := r.Clock()
	var bytes int64
	for {
		for i := 0; i < batch; i++ {
			h.Write(buf)
		}
		bytes += int64(batch * len(buf))
		el := r.Clock() - start
		if el >= d {
			break
		}
		if ctx.Err() != nil {
			return 0, 0, ctx.Err()
		}
	}
	sum := h.Sum(nil)
	el := r.Clock() - start
	sink ^= sum[0]
	return bytes, el, nil
}

func (r Runner) latencyTrial(ctx context.Context, a hashing.Algorithm, msg []byte, d time.Duration) (int64, time.Duration, error) {
	batch := 1024
	var out []byte
	start := r.Clock()
	var ops int64
	for {
		for i := 0; i < batch; i++ {
			h := a.New()
			h.Write(msg)
			out = h.Sum(out[:0])
		}
		ops += int64(batch)
		if r.Clock()-start >= d {
			break
		}
		if ctx.Err() != nil {
			return 0, 0, ctx.Err()
		}
	}
	el := r.Clock() - start
	sink ^= out[0]
	return ops, el, nil
}

// Run executes p. On cancellation it returns the partial result and ctx.Err().
func (r Runner) Run(ctx context.Context, p Params, progress func(Progress)) (*Result, error) {
	algs, err := p.Validate()
	if err != nil {
		return nil, err
	}
	if r.Clock == nil {
		r.Clock = RealClock()
	}
	if progress == nil {
		progress = func(Progress) {}
	}
	ids := make([]string, len(algs))
	byID := map[string]hashing.Algorithm{}
	for i, a := range algs {
		ids[i] = a.ID
		byID[a.ID] = a
	}
	res := &Result{Params: p, Host: HostInfo(), StartedAt: time.Now().UTC().Format(time.RFC3339)}
	if p.Mode == ModeFile {
		res.Host.Notes = append(res.Host.Notes, "File mode includes open, metadata checks, OS read path and page cache effects; repeats are usually served from cache and are not raw disk speed.")
		return r.runFile(ctx, p, algs, res, progress)
	}
	d := time.Duration(p.DurationSec * float64(time.Second))
	var buf []byte
	if p.Mode == ModeStreaming {
		buf = fillBuffer(p.BlockSize)
	} else {
		buf = fillBuffer(p.MessageSize)
	}
	trial := r.streamTrial
	if p.Mode == ModeLatency {
		trial = r.latencyTrial
	}
	total := len(ids) * p.Repeats
	done := 0
	warmed := map[string]bool{}
	for rep := 0; rep < p.Repeats; rep++ {
		order := Order(ids, rep)
		res.Orders = append(res.Orders, order)
		for pos, id := range order {
			a := byID[id]
			if !warmed[id] && !p.SkipWarmUp {
				progress(Progress{Phase: "warm-up", Algorithm: a.Name, Repeat: rep + 1, Done: done, Total: total})
				if _, _, err := trial(ctx, a, buf, WarmUp); err != nil {
					return r.finish(res, true), err
				}
				warmed[id] = true
			}
			progress(Progress{Phase: "measuring", Algorithm: a.Name, Repeat: rep + 1, Done: done, Total: total})
			n, el, err := trial(ctx, a, buf, d)
			if err != nil {
				return r.finish(res, true), err
			}
			s := Sample{AlgorithmID: id, Repeat: rep + 1, Position: pos + 1, ElapsedNs: el.Nanoseconds()}
			if p.Mode == ModeStreaming {
				s.Bytes, s.Ops = n, n/int64(len(buf))
				s.BytesPerSec = Rate(n, el)
			} else {
				s.Ops, s.Bytes = n, n*int64(len(buf))
				s.BytesPerSec = Rate(s.Bytes, el)
				if n > 0 {
					s.NsPerOp = float64(el.Nanoseconds()) / float64(n)
				}
			}
			res.Samples = append(res.Samples, s)
			done++
		}
	}
	progress(Progress{Phase: "done", Done: done, Total: total})
	return r.finish(res, false), nil
}

func (r Runner) runFile(ctx context.Context, p Params, algs []hashing.Algorithm, res *Result, progress func(Progress)) (*Result, error) {
	groups := [][]hashing.Algorithm{}
	if p.Combined {
		groups = append(groups, algs)
	} else {
		for _, a := range algs {
			groups = append(groups, []hashing.Algorithm{a})
		}
	}
	ids := make([]string, len(groups))
	for i, g := range groups {
		if len(g) == 1 && !p.Combined {
			ids[i] = g[0].ID
		} else {
			ids[i] = "combined"
		}
	}
	total := len(groups) * p.Repeats
	done := 0
	buf := make([]byte, hashing.DefaultBufferSize)
	for rep := 0; rep < p.Repeats; rep++ {
		order := Order(ids, rep)
		res.Orders = append(res.Orders, order)
		for pos, id := range order {
			g := groups[indexOf(ids, id)]
			progress(Progress{Phase: "reading", Algorithm: id, Repeat: rep + 1, Done: done, Total: total})
			start := r.Clock()
			f, meta, err := filesystem.OpenRegular(p.FilePath)
			if err != nil {
				return r.finish(res, true), fmt.Errorf("open: %v", err)
			}
			ds, n, err := hashing.HashReaderAlgs(ctx, f, g, buf, nil)
			f.Close()
			el := r.Clock() - start
			if ctx.Err() != nil {
				return r.finish(res, true), ctx.Err()
			}
			if err != nil {
				return r.finish(res, true), err
			}
			res.FileSize = meta.Size
			s := Sample{AlgorithmID: id, Repeat: rep + 1, Position: pos + 1, Bytes: n, Ops: 1, ElapsedNs: el.Nanoseconds(), BytesPerSec: Rate(n, el)}
			var hx []string
			for _, d := range ds {
				hx = append(hx, d.AlgorithmID+"="+d.Hex())
			}
			s.Digest = strings.Join(hx, " ")
			res.Samples = append(res.Samples, s)
			done++
		}
	}
	progress(Progress{Phase: "done", Done: done, Total: total})
	return r.finish(res, false), nil
}

func indexOf(xs []string, v string) int {
	for i, x := range xs {
		if x == v {
			return i
		}
	}
	return -1
}

func (r Runner) finish(res *Result, partial bool) *Result {
	res.Partial = partial
	res.Summaries = Summarize(res.Params.Mode, res.Samples)
	if res.Samples == nil {
		res.Samples = []Sample{}
	}
	return res
}

// Summarize computes per-algorithm statistics in first-seen order.
func Summarize(mode string, samples []Sample) []Summary {
	var order []string
	vals := map[string][]float64{}
	for _, s := range samples {
		if _, ok := vals[s.AlgorithmID]; !ok {
			order = append(order, s.AlgorithmID)
		}
		v := s.BytesPerSec
		if mode == ModeLatency {
			v = s.NsPerOp
		}
		vals[s.AlgorithmID] = append(vals[s.AlgorithmID], v)
	}
	out := []Summary{}
	for _, id := range order {
		xs := vals[id]
		sm := Summary{AlgorithmID: id, Name: id, Samples: len(xs), Median: Median(xs), Min: math.Inf(1), Max: math.Inf(-1), Metric: "bytes_per_second"}
		if a, ok := hashing.Lookup(id); ok {
			sm.Name = a.Name
		} else if id == "combined" {
			sm.Name = "Combined (single pass)"
		}
		if mode == ModeLatency {
			sm.Metric = "ns_per_op"
		}
		var sum float64
		for _, x := range xs {
			sum += x
			sm.Min = math.Min(sm.Min, x)
			sm.Max = math.Max(sm.Max, x)
		}
		sm.Mean = sum / float64(len(xs))
		if len(xs) > 1 {
			var ss float64
			for _, x := range xs {
				ss += (x - sm.Mean) * (x - sm.Mean)
			}
			sm.SD = math.Sqrt(ss / float64(len(xs)-1))
		}
		if mode == ModeLatency && sm.Median > 0 {
			sm.HashesPerS = 1e9 / sm.Median
		}
		out = append(out, sm)
	}
	return out
}

// HostInfo collects environment facts available without elevation.
func HostInfo() Host {
	h := Host{OS: runtime.GOOS, Arch: runtime.GOARCH, LogicalCPU: runtime.NumCPU(), GoVersion: runtime.Version(), Workers: 1, Libraries: map[string]string{}}
	h.CPU, h.CPUSource = cpuName()
	h.BuildMode = "unknown"
	if bi, ok := debug.ReadBuildInfo(); ok {
		for _, s := range bi.Settings {
			if s.Key == "-buildmode" {
				h.BuildMode = s.Value
			}
		}
		for _, d := range bi.Deps {
			switch d.Path {
			case "golang.org/x/crypto", "github.com/zeebo/blake3":
				h.Libraries[d.Path] = d.Version
			}
		}
	}
	h.Libraries["crypto (Go standard library)"] = runtime.Version()
	h.Notes = []string{
		"Single application worker. Library-internal SIMD/assembly paths may be used automatically; HashLab does not detect or report CPU features.",
		"Results depend on CPU frequency scaling, power and thermal state, cache effects and other workloads.",
	}
	return h
}
