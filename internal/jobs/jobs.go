// Package jobs runs long operations with explicit states, throttled progress
// snapshots, idempotent cancellation and bounded result paging.
package jobs

import (
	"context"
	"errors"
	"fmt"
	"strconv"
	"sync"
	"time"
)

// State of a job. Terminal states are immutable.
type State string

const (
	Queued              State = "queued"
	Scanning            State = "scanning"
	Running             State = "running"
	Cancelling          State = "cancelling"
	Completed           State = "completed"
	CompletedWithErrors State = "completed_with_errors"
	Cancelled           State = "cancelled"
	Failed              State = "failed"
)

// Terminal reports whether s is final.
func (s State) Terminal() bool {
	return s == Completed || s == CompletedWithErrors || s == Cancelled || s == Failed
}

// ErrBusy is returned when a heavy job is already active.
var ErrBusy = errors.New("another heavy job is running; wait for it to finish or cancel it")

// ErrNotFound is returned for unknown job IDs.
var ErrNotFound = errors.New("job not found")

// Snapshot is the bridge-visible state of a job. 64-bit byte counters are
// decimal strings to stay exact in JavaScript.
type Snapshot struct {
	JobID       string           `json:"jobId"`
	Kind        string           `json:"kind"`
	Label       string           `json:"label"`
	Heavy       bool             `json:"heavy"`
	Seq         uint64           `json:"seq"`
	State       State            `json:"state"`
	Phase       string           `json:"phase"`
	FilesDone   int64            `json:"filesDone"`
	FilesTotal  int64            `json:"filesTotal"` // -1 unknown
	BytesDone   string           `json:"bytesDone"`
	BytesTotal  string           `json:"bytesTotal"` // "-1" unknown
	AlgBytes    string           `json:"algBytes"`
	RateBps     float64          `json:"rateBps"`
	EtaSeconds  float64          `json:"etaSeconds"` // -1 when no defensible estimate
	ElapsedMs   int64            `json:"elapsedMs"`
	Current     string           `json:"current"`
	Message     string           `json:"message"`
	Error       string           `json:"error"`
	Counters    map[string]int64 `json:"counters"`
	ResultCount int              `json:"resultCount"`
	StartedAt   string           `json:"startedAt"`
}

// Progress is mutable job progress, updated via Job.Update.
type Progress struct {
	Phase      string
	FilesDone  int64
	FilesTotal int64
	BytesDone  int64
	BytesTotal int64
	AlgBytes   int64
	Current    string
	Message    string
	Counters   map[string]int64
}

// Pager returns a page of result rows and the filtered total.
type Pager func(offset, limit int, filter string) (rows []any, total int)

// Job is one running or finished operation.
type Job struct {
	mu        sync.Mutex
	id        string
	kind      string
	label     string
	heavy     bool
	state     State
	seq       uint64
	prog      Progress
	errMsg    string
	hadErrors bool
	start     time.Time
	end       time.Time
	wall      time.Time
	ctx       context.Context
	cancel    context.CancelFunc
	dirty     bool
	done      chan struct{}
	pager     Pager
	count     func() int
	data      any
	result    any
}

// ID returns the job ID.
func (j *Job) ID() string { return j.id }

// Kind returns the job kind.
func (j *Job) Kind() string { return j.kind }

// Context returns the job's cancellation context.
func (j *Job) Context() context.Context { return j.ctx }

// Done is closed when the job reaches a terminal state.
func (j *Job) Done() <-chan struct{} { return j.done }

// Update mutates progress under the job lock and marks it for emission.
func (j *Job) Update(fn func(p *Progress)) {
	j.mu.Lock()
	if !j.state.Terminal() {
		fn(&j.prog)
		j.dirty = true
	}
	j.mu.Unlock()
}

// SetState moves a non-terminal job to scanning/running.
func (j *Job) SetState(s State) {
	j.mu.Lock()
	if !j.state.Terminal() && j.state != Cancelling && !s.Terminal() {
		j.state = s
		j.dirty = true
	}
	j.mu.Unlock()
}

// MarkErrors records that some items failed (completed_with_errors).
func (j *Job) MarkErrors() {
	j.mu.Lock()
	j.hadErrors = true
	j.mu.Unlock()
}

// SetPager installs the result pager and counter.
func (j *Job) SetPager(p Pager, count func() int) {
	j.mu.Lock()
	j.pager, j.count = p, count
	j.mu.Unlock()
}

// SetData stores job-kind specific state for later RPCs (e.g. exports).
func (j *Job) SetData(d any) {
	j.mu.Lock()
	j.data = d
	j.mu.Unlock()
}

// Data returns job-kind specific state.
func (j *Job) Data() any {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.data
}

// SetResult stores a summary result object (returned by GetJobResult).
func (j *Job) SetResult(r any) {
	j.mu.Lock()
	j.result = r
	j.dirty = true
	j.mu.Unlock()
}

// Result returns the summary result object.
func (j *Job) Result() any {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.result
}

// State returns the current state.
func (j *Job) State() State {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.state
}

// Page returns a page of results.
func (j *Job) Page(offset, limit int, filter string) ([]any, int) {
	j.mu.Lock()
	p := j.pager
	j.mu.Unlock()
	if p == nil {
		return []any{}, 0
	}
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	if offset < 0 {
		offset = 0
	}
	return p(offset, limit, filter)
}

// Snapshot returns the current bridge state.
func (j *Job) Snapshot() Snapshot {
	j.mu.Lock()
	defer j.mu.Unlock()
	return j.snapshotLocked(time.Now())
}

func (j *Job) snapshotLocked(now time.Time) Snapshot {
	end := now
	if !j.end.IsZero() {
		end = j.end
	}
	elapsed := end.Sub(j.start) // monotonic
	s := Snapshot{
		JobID: j.id, Kind: j.kind, Label: j.label, Heavy: j.heavy, Seq: j.seq, State: j.state,
		Phase: j.prog.Phase, FilesDone: j.prog.FilesDone, FilesTotal: j.prog.FilesTotal,
		BytesDone: strconv.FormatInt(j.prog.BytesDone, 10), BytesTotal: strconv.FormatInt(j.prog.BytesTotal, 10),
		AlgBytes: strconv.FormatInt(j.prog.AlgBytes, 10), ElapsedMs: elapsed.Milliseconds(),
		Current: j.prog.Current, Message: j.prog.Message, Error: j.errMsg, EtaSeconds: -1,
		StartedAt: j.wall.UTC().Format(time.RFC3339), Counters: map[string]int64{},
	}
	for k, v := range j.prog.Counters {
		s.Counters[k] = v
	}
	if j.count != nil {
		s.ResultCount = j.count()
	}
	if sec := elapsed.Seconds(); sec > 0 && j.prog.BytesDone > 0 {
		s.RateBps = float64(j.prog.BytesDone) / sec
		if !j.state.Terminal() && j.prog.BytesTotal > 0 && sec >= 1 && j.prog.BytesDone <= j.prog.BytesTotal {
			s.EtaSeconds = float64(j.prog.BytesTotal-j.prog.BytesDone) / s.RateBps
		}
	}
	return s
}

// RunFunc executes a job. Returning an error fails the job unless the
// context was cancelled, in which case the job is cancelled.
type RunFunc func(ctx context.Context, j *Job) error

// Manager owns all jobs.
type Manager struct {
	mu       sync.Mutex
	jobs     map[string]*Job
	order    []string
	next     uint64
	emit     func(Snapshot)
	onFinish func(*Job, Snapshot)
	interval time.Duration
	wg       sync.WaitGroup
}

// NewManager creates a manager. emit receives throttled snapshots (at most
// one per interval per job, plus immediate state transitions).
func NewManager(emit func(Snapshot), interval time.Duration) *Manager {
	if interval <= 0 {
		interval = 150 * time.Millisecond
	}
	if emit == nil {
		emit = func(Snapshot) {}
	}
	return &Manager{jobs: map[string]*Job{}, emit: emit, interval: interval}
}

// OnFinish registers a callback invoked once per job after it terminates.
func (m *Manager) OnFinish(f func(*Job, Snapshot)) {
	m.mu.Lock()
	m.onFinish = f
	m.mu.Unlock()
}

// Start launches a job. Heavy jobs are mutually exclusive.
func (m *Manager) Start(kind, label string, heavy bool, run RunFunc) (*Job, error) {
	m.mu.Lock()
	if heavy {
		for _, id := range m.order {
			o := m.jobs[id]
			if o.heavy && !o.State().Terminal() {
				m.mu.Unlock()
				return nil, ErrBusy
			}
		}
	}
	m.next++
	ctx, cancel := context.WithCancel(context.Background())
	j := &Job{
		id: fmt.Sprintf("job-%d", m.next), kind: kind, label: label, heavy: heavy, state: Queued,
		start: time.Now(), wall: time.Now(), ctx: ctx, cancel: cancel, done: make(chan struct{}),
		prog: Progress{FilesTotal: -1, BytesTotal: -1, Counters: map[string]int64{}},
	}
	m.jobs[j.id] = j
	m.order = append(m.order, j.id)
	m.wg.Add(1)
	m.mu.Unlock()

	m.publish(j)
	go m.run(j, run)
	return j, nil
}

func (m *Manager) publish(j *Job) {
	j.mu.Lock()
	j.seq++
	j.dirty = false
	s := j.snapshotLocked(time.Now())
	j.mu.Unlock()
	m.emit(s)
}

func (m *Manager) run(j *Job, run RunFunc) {
	defer m.wg.Done()
	stop := make(chan struct{})
	ticker := time.NewTicker(m.interval)
	go func() {
		defer ticker.Stop()
		for {
			select {
			case <-stop:
				return
			case <-ticker.C:
				j.mu.Lock()
				d := j.dirty && !j.state.Terminal()
				j.mu.Unlock()
				if d {
					m.publish(j)
				}
			}
		}
	}()

	var err error
	func() {
		defer func() {
			if r := recover(); r != nil {
				err = fmt.Errorf("internal error in %s job: %v", j.kind, r)
			}
		}()
		j.SetState(Running)
		err = run(j.ctx, j)
	}()
	close(stop)

	j.mu.Lock()
	switch {
	case j.ctx.Err() != nil:
		j.state = Cancelled
		if err != nil && !errors.Is(err, context.Canceled) {
			j.errMsg = err.Error()
		}
	case err != nil:
		j.state = Failed
		j.errMsg = err.Error()
	case j.hadErrors:
		j.state = CompletedWithErrors
	default:
		j.state = Completed
	}
	j.end = time.Now()
	j.cancel()
	j.mu.Unlock()
	m.publish(j)
	close(j.done)

	m.mu.Lock()
	f := m.onFinish
	m.mu.Unlock()
	if f != nil {
		f(j, j.Snapshot())
	}
}

// Get returns a job by ID.
func (m *Manager) Get(id string) (*Job, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	j, ok := m.jobs[id]
	if !ok {
		return nil, ErrNotFound
	}
	return j, nil
}

// Cancel requests cancellation; idempotent and a no-op for finished jobs.
func (m *Manager) Cancel(id string) error {
	j, err := m.Get(id)
	if err != nil {
		return err
	}
	j.mu.Lock()
	changed := false
	if !j.state.Terminal() && j.state != Cancelling {
		j.state = Cancelling
		changed = true
	}
	j.mu.Unlock()
	j.cancel()
	if changed {
		m.publish(j)
	}
	return nil
}

// List returns snapshots of all jobs, newest first.
func (m *Manager) List() []Snapshot {
	m.mu.Lock()
	js := make([]*Job, 0, len(m.order))
	for _, id := range m.order {
		js = append(js, m.jobs[id])
	}
	m.mu.Unlock()
	out := make([]Snapshot, 0, len(js))
	for i := len(js) - 1; i >= 0; i-- {
		out = append(out, js[i].Snapshot())
	}
	return out
}

// Active reports the number of non-terminal jobs.
func (m *Manager) Active() int {
	n := 0
	for _, s := range m.List() {
		if !s.State.Terminal() {
			n++
		}
	}
	return n
}

// ClearFinished removes terminal jobs, except those listed in keep.
func (m *Manager) ClearFinished(keep map[string]bool) int {
	m.mu.Lock()
	defer m.mu.Unlock()
	n := 0
	order := m.order[:0]
	for _, id := range m.order {
		j := m.jobs[id]
		if j.State().Terminal() && !keep[id] {
			delete(m.jobs, id)
			n++
			continue
		}
		order = append(order, id)
	}
	m.order = order
	return n
}

// Shutdown cancels all jobs and waits up to timeout for them to stop.
func (m *Manager) Shutdown(timeout time.Duration) bool {
	m.mu.Lock()
	ids := append([]string(nil), m.order...)
	m.mu.Unlock()
	for _, id := range ids {
		m.Cancel(id)
	}
	done := make(chan struct{})
	go func() { m.wg.Wait(); close(done) }()
	select {
	case <-done:
		return true
	case <-time.After(timeout):
		return false
	}
}
