package jobs

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"testing"
	"time"
)

type recorder struct {
	mu   sync.Mutex
	snap []Snapshot
}

func (r *recorder) emit(s Snapshot) { r.mu.Lock(); r.snap = append(r.snap, s); r.mu.Unlock() }
func (r *recorder) all() []Snapshot {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]Snapshot(nil), r.snap...)
}

func wait(t *testing.T, j *Job) {
	t.Helper()
	select {
	case <-j.Done():
	case <-time.After(5 * time.Second):
		t.Fatal("job did not finish")
	}
}

func TestLifecycleStates(t *testing.T) {
	m := NewManager(nil, 10*time.Millisecond)
	ok, _ := m.Start("t", "ok", false, func(ctx context.Context, j *Job) error { return nil })
	bad, _ := m.Start("t", "bad", false, func(ctx context.Context, j *Job) error { return errors.New("x") })
	part, _ := m.Start("t", "part", false, func(ctx context.Context, j *Job) error { j.MarkErrors(); return nil })
	pan, _ := m.Start("t", "panic", false, func(ctx context.Context, j *Job) error { panic("boom") })
	for _, j := range []*Job{ok, bad, part, pan} {
		wait(t, j)
	}
	if ok.State() != Completed || bad.State() != Failed || part.State() != CompletedWithErrors || pan.State() != Failed {
		t.Fatalf("states: %s %s %s %s", ok.State(), bad.State(), part.State(), pan.State())
	}
	if pan.Snapshot().Error == "" {
		t.Fatal("panic not reported")
	}
}

func TestCancelIdempotentAndNeverCompleted(t *testing.T) {
	rec := &recorder{}
	m := NewManager(rec.emit, 10*time.Millisecond)
	started := make(chan struct{})
	j, _ := m.Start("t", "c", true, func(ctx context.Context, j *Job) error {
		close(started)
		<-ctx.Done()
		return nil // even a nil return after cancel must not be "completed"
	})
	<-started
	t0 := time.Now()
	m.Cancel(j.ID())
	m.Cancel(j.ID())
	wait(t, j)
	if time.Since(t0) > 250*time.Millisecond {
		t.Fatalf("cancellation acknowledgement too slow: %v", time.Since(t0))
	}
	if j.State() != Cancelled {
		t.Fatalf("state %s", j.State())
	}
	m.Cancel(j.ID()) // after terminal: no-op
	if j.State() != Cancelled {
		t.Fatal("terminal state mutated")
	}
	// Sequence numbers strictly increase.
	var last uint64
	for _, s := range rec.all() {
		if s.Seq <= last {
			t.Fatalf("non-monotonic seq %d after %d", s.Seq, last)
		}
		last = s.Seq
	}
	if rec.all()[len(rec.all())-1].State != Cancelled {
		t.Fatal("final emitted snapshot is not cancelled")
	}
}

func TestHeavyExclusivity(t *testing.T) {
	m := NewManager(nil, 10*time.Millisecond)
	release := make(chan struct{})
	j, err := m.Start("t", "h1", true, func(ctx context.Context, j *Job) error { <-release; return nil })
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.Start("t", "h2", true, func(ctx context.Context, j *Job) error { return nil }); !errors.Is(err, ErrBusy) {
		t.Fatalf("expected ErrBusy, got %v", err)
	}
	light, err := m.Start("t", "light", false, func(ctx context.Context, j *Job) error { return nil })
	if err != nil {
		t.Fatal("light job blocked by heavy job")
	}
	wait(t, light)
	close(release)
	wait(t, j)
	if _, err := m.Start("t", "h3", true, func(ctx context.Context, j *Job) error { return nil }); err != nil {
		t.Fatal(err)
	}
}

func TestThrottledProgressAndSnapshot(t *testing.T) {
	rec := &recorder{}
	m := NewManager(rec.emit, 100*time.Millisecond)
	j, _ := m.Start("t", "p", false, func(ctx context.Context, j *Job) error {
		deadline := time.Now().Add(500 * time.Millisecond)
		for i := int64(0); time.Now().Before(deadline); i++ {
			j.Update(func(p *Progress) { p.BytesDone = i; p.BytesTotal = 1 << 40 })
		}
		return nil
	})
	wait(t, j)
	n := len(rec.all())
	// ~5 ticks + queued + running/final transitions; never per-update.
	if n > 12 {
		t.Fatalf("too many events: %d", n)
	}
	s := j.Snapshot()
	if s.BytesTotal != "1099511627776" {
		t.Fatalf("exact 64-bit counter not preserved: %s", s.BytesTotal)
	}
	if s.EtaSeconds != -1 {
		t.Fatal("terminal job reports ETA")
	}
}

func TestPagingAndClear(t *testing.T) {
	m := NewManager(nil, 10*time.Millisecond)
	rows := make([]any, 250)
	for i := range rows {
		rows[i] = i
	}
	j, _ := m.Start("t", "rows", false, func(ctx context.Context, j *Job) error {
		j.SetPager(func(off, lim int, _ string) ([]any, int) {
			if off > len(rows) {
				off = len(rows)
			}
			end := min(off+lim, len(rows))
			return rows[off:end], len(rows)
		}, func() int { return len(rows) })
		return nil
	})
	wait(t, j)
	page, total := j.Page(200, 100, "")
	if total != 250 || len(page) != 50 || page[0] != 200 {
		t.Fatalf("page: total %d len %d", total, len(page))
	}
	if _, total := j.Page(0, 10000, ""); total != 250 {
		t.Fatal("limit not clamped safely")
	}
	if m.ClearFinished(nil) != 1 {
		t.Fatal("clear finished")
	}
	if _, err := m.Get(j.ID()); !errors.Is(err, ErrNotFound) {
		t.Fatal("job not removed")
	}
}

func TestNoGoroutineLeak(t *testing.T) {
	before := runtime.NumGoroutine()
	m := NewManager(nil, 5*time.Millisecond)
	for i := 0; i < 50; i++ {
		j, _ := m.Start("t", "x", false, func(ctx context.Context, j *Job) error { return nil })
		wait(t, j)
	}
	if !m.Shutdown(time.Second) {
		t.Fatal("shutdown timed out")
	}
	time.Sleep(50 * time.Millisecond)
	if after := runtime.NumGoroutine(); after > before+2 {
		t.Fatalf("goroutine leak: %d -> %d", before, after)
	}
}
