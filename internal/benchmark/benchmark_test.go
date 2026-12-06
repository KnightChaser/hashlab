package benchmark

import (
	"context"
	"math"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// fakeClock advances by step on every call.
func fakeClock(step time.Duration) Clock {
	var t time.Duration
	return func() time.Duration { t += step; return t }
}

func TestMedianRateOrder(t *testing.T) {
	if Median([]float64{3, 1, 2}) != 2 || Median([]float64{4, 1, 3, 2}) != 2.5 || Median(nil) != 0 {
		t.Fatal("median")
	}
	if Rate(100, 0) != 0 || Rate(100, -time.Second) != 0 || Rate(1e6, time.Second) != 1e6 {
		t.Fatal("rate guard")
	}
	o := Order([]string{"a", "b", "c"}, 1)
	if strings.Join(o, "") != "bca" || strings.Join(Order([]string{"a", "b", "c"}, 3), "") != "abc" {
		t.Fatal("rotation")
	}
}

func TestStreamingAccountingWithFakeClock(t *testing.T) {
	// Each clock read advances 100 ms; trial 0.25 s => start + 3 checks + final.
	r := Runner{Clock: fakeClock(100 * time.Millisecond)}
	p := Params{Mode: ModeStreaming, Algorithms: []string{"sha256", "md5"}, BlockSize: 1 << 20, DurationSec: 0.25, Repeats: 3, SkipWarmUp: true}
	res, err := r.Run(context.Background(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 6 || len(res.Summaries) != 2 || res.Partial {
		t.Fatalf("samples %d", len(res.Samples))
	}
	for _, s := range res.Samples {
		// batch = 4 writes of 1 MiB per clock check; 3 checks before >= 250ms.
		if s.Bytes != 3*4<<20 || s.ElapsedNs != int64(400*time.Millisecond) {
			t.Fatalf("accounting: %+v", s)
		}
		if math.Abs(s.BytesPerSec-float64(s.Bytes)/0.4) > 1e-6 {
			t.Fatal("rate")
		}
	}
	if strings.Join(res.Orders[0], ",") != "sha256,md5" || strings.Join(res.Orders[1], ",") != "md5,sha256" {
		t.Fatalf("orders %v", res.Orders)
	}
	if res.Summaries[0].Samples != 3 || res.Summaries[0].SD != 0 {
		t.Fatalf("summary %+v", res.Summaries[0])
	}
}

func TestWarmUpNotRecorded(t *testing.T) {
	r := Runner{Clock: fakeClock(100 * time.Millisecond)}
	calls := 0
	p := Params{Mode: ModeLatency, Algorithms: []string{"sha256"}, MessageSize: 64, DurationSec: 0.25, Repeats: 2}
	res, err := r.Run(context.Background(), p, func(pr Progress) {
		if pr.Phase == "warm-up" {
			calls++
		}
	})
	if err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(res.Samples) != 2 {
		t.Fatalf("warm-up calls %d samples %d", calls, len(res.Samples))
	}
	s := res.Summaries[0]
	if s.Metric != "ns_per_op" || s.HashesPerS <= 0 || res.Samples[0].NsPerOp <= 0 {
		t.Fatalf("%+v", s)
	}
}

func TestValidationAndCancel(t *testing.T) {
	bad := []Params{
		{Mode: ModeStreaming, Algorithms: []string{"sha256"}, BlockSize: 1000, DurationSec: 1, Repeats: 1},
		{Mode: ModeStreaming, Algorithms: []string{"sha256"}, BlockSize: 1 << 20, DurationSec: 0.1, Repeats: 1},
		{Mode: ModeStreaming, Algorithms: []string{"sha256"}, BlockSize: 1 << 20, DurationSec: 1, Repeats: 11},
		{Mode: ModeLatency, Algorithms: []string{"sha256"}, MessageSize: 7, DurationSec: 1, Repeats: 1},
		{Mode: ModeFile, Algorithms: []string{"sha256"}, Repeats: 1},
		{Mode: "x", Algorithms: []string{"sha256"}, Repeats: 1},
	}
	for _, p := range bad {
		if _, err := (Runner{}).Run(context.Background(), p, nil); err == nil {
			t.Errorf("accepted %+v", p)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	res, err := Runner{Clock: fakeClock(time.Millisecond)}.Run(ctx, Params{Mode: ModeStreaming, Algorithms: []string{"sha256"}, BlockSize: 4 << 10, DurationSec: 1, Repeats: 2, SkipWarmUp: true}, nil)
	if err == nil || !res.Partial || len(res.Samples) != 0 {
		t.Fatal("cancel must produce partial result without samples")
	}
}

func TestFileModeIncludingEmpty(t *testing.T) {
	dir := t.TempDir()
	empty := filepath.Join(dir, "empty.bin")
	os.WriteFile(empty, nil, 0o644)
	data := filepath.Join(dir, "abc.bin")
	os.WriteFile(data, []byte("abc"), 0o644)
	r := Runner{Clock: fakeClock(time.Millisecond)}
	res, err := r.Run(context.Background(), Params{Mode: ModeFile, Algorithms: []string{"sha256"}, FilePath: empty, Repeats: 2}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.Samples[0].Bytes != 0 || res.Samples[0].BytesPerSec != 0 || res.Samples[0].ElapsedNs <= 0 {
		t.Fatalf("empty file: %+v", res.Samples[0])
	}
	res, err = r.Run(context.Background(), Params{Mode: ModeFile, Algorithms: []string{"sha256", "sha512"}, FilePath: data, Repeats: 1, Combined: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Samples) != 1 || res.Samples[0].AlgorithmID != "combined" || res.Samples[0].Bytes != 3 ||
		!strings.Contains(res.Samples[0].Digest, "sha256=ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad") {
		t.Fatalf("combined: %+v", res.Samples)
	}
}

func TestRealSmoke(t *testing.T) {
	res, err := Runner{}.Run(context.Background(), Params{Mode: ModeStreaming, Algorithms: []string{"sha256"}, BlockSize: 64 << 10, DurationSec: 0.25, Repeats: 1, SkipWarmUp: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	s := res.Samples[0]
	if s.Bytes <= 0 || s.ElapsedNs < int64(250*time.Millisecond) || s.BytesPerSec <= 0 {
		t.Fatalf("%+v", s)
	}
	t.Logf("SHA-256 smoke: %.1f MiB/s on %s", s.BytesPerSec/(1<<20), res.Host.CPU)
}
