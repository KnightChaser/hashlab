package avalanche

import (
	"context"
	"math"
	"testing"

	"github.com/KnightChaser/hashlab/internal/hashing"
)

func alg(id string) hashing.Algorithm { a, _ := hashing.Lookup(id); return a }

func TestHammingBounds(t *testing.T) {
	a := []byte{0x00, 0xff, 0x0f}
	if d, _, _ := Hamming(a, a); d != 0 {
		t.Fatal("identical must be 0")
	}
	b := []byte{0xff, 0x00, 0xf0}
	if d, x, _ := Hamming(a, b); d != 24 || x[0] != 0xff {
		t.Fatalf("all opposite: %d", d)
	}
	if _, _, err := Hamming(a, a[:2]); err == nil {
		t.Fatal("length mismatch accepted")
	}
}

func TestFlipBit(t *testing.T) {
	in := []byte("abc")
	out, err := FlipBit(in, 2, 0)
	if err != nil || string(out) != "abb" || string(in) != "abc" {
		t.Fatalf("flip bit0 (LSB): %q %v", out, err)
	}
	out, _ = FlipBit(in, 0, 7)
	if out[0] != 'a'^0x80 {
		t.Fatal("bit 7 is MSB")
	}
	if d, _, _ := Hamming(in, out); d != 1 {
		t.Fatal("exactly one input bit")
	}
	for _, c := range [][2]int{{-1, 0}, {3, 0}, {0, -1}, {0, 8}} {
		if _, err := FlipBit(in, c[0], c[1]); err == nil {
			t.Errorf("accepted %v", c)
		}
	}
	if _, err := FlipBit(nil, 0, 0); err == nil {
		t.Fatal("empty input accepted")
	}
}

func TestCompareKnownDigests(t *testing.T) {
	// Independent values from Python hashlib.
	s := Compare(alg("sha256"), []byte("abc"), []byte("abb"))
	if s.DigestB != "715edf8ba8729420cd4d1ce85ed61954a9f531f8c548df728c407effe839296d" || s.Distance != 124 {
		t.Fatalf("%+v", s)
	}
	if s.InputDistance != 1 || !s.SingleBitTrial || math.Abs(s.Percent-100*124.0/256) > 1e-12 {
		t.Fatalf("%+v", s)
	}
	if s := Compare(alg("sha512"), []byte("abc"), []byte("abb")); s.Distance != 271 {
		t.Fatalf("sha512 distance %d", s.Distance)
	}
	if s := Compare(alg("sha256"), []byte("abc"), []byte("abcd")); s.InputDistance != -1 || s.SingleBitTrial {
		t.Fatal("different lengths must be N/A")
	}
}

func TestBinomialReference(t *testing.T) {
	for _, n := range []int{8, 256, 512} {
		p := BinomialPMF(n)
		var sum, mean, m2 float64
		for k, v := range p {
			sum += v
			mean += float64(k) * v
		}
		for k, v := range p {
			m2 += (float64(k) - mean) * (float64(k) - mean) * v
		}
		if math.Abs(sum-1) > 1e-9 || math.Abs(mean-float64(n)/2) > 1e-9 || math.Abs(math.Sqrt(m2)-math.Sqrt(float64(n))/2) > 1e-9 {
			t.Fatalf("n=%d sum %v mean %v sd %v", n, sum, mean, math.Sqrt(m2))
		}
	}
	if p := BinomialPMF(8); math.Abs(p[4]-70.0/256) > 1e-12 {
		t.Fatal("C(8,4)/256")
	}
}

func TestBatchReproducibleAndConsistent(t *testing.T) {
	p := BatchParams{AlgorithmID: "sha256", InputLen: 32, Trials: 2000, Seed: 42, Mode: ModeRandom}
	r1, err := RunBatch(context.Background(), p, nil)
	if err != nil {
		t.Fatal(err)
	}
	r2, _ := RunBatch(context.Background(), p, nil)
	if r1.Mean != r2.Mean || *r1.SD != *r2.SD {
		t.Fatal("same seed not reproducible")
	}
	for i := range r1.Histogram {
		if r1.Histogram[i] != r2.Histogram[i] {
			t.Fatal("histogram differs")
		}
	}
	p.Seed = 43
	r3, _ := RunBatch(context.Background(), p, nil)
	if r3.Mean == r1.Mean {
		t.Log("different seed produced same mean (possible but unlikely)")
	}
	var n, s int64
	for k, c := range r1.Histogram {
		n += c
		s += int64(k) * c
	}
	if n != 2000 || math.Abs(float64(s)/2000-r1.Mean) > 1e-9 {
		t.Fatal("histogram/mean inconsistent")
	}
	var flips int64
	for _, c := range r1.BitFlips {
		if c < 0 || c > 2000 {
			t.Fatal("bit count out of range")
		}
		flips += c
	}
	if flips != s {
		t.Fatal("per-bit flips must sum to total distance")
	}
	if r1.IdealMean != 128 || r1.IdealSD != 8 || r1.Min > r1.Max {
		t.Fatal("reference moments")
	}
	var e float64
	for _, v := range r1.Expected {
		e += v
	}
	if math.Abs(e-2000) > 1e-6 {
		t.Fatal("expected counts must sum to N")
	}
}

func TestBatchEdgeCases(t *testing.T) {
	r, _ := RunBatch(context.Background(), BatchParams{AlgorithmID: "sha512", InputLen: 1, Trials: 1, Seed: 1, Mode: ModeRandom}, nil)
	if r.SD != nil || r.Completed != 1 || r.IdealMean != 256 || math.Abs(r.IdealSD-math.Sqrt(128)) > 1e-12 {
		t.Fatalf("N=1: %+v", r)
	}
	r, _ = RunBatch(context.Background(), BatchParams{AlgorithmID: "sha256", InputLen: 4, Seed: 7, Mode: ModeFixedBase}, nil)
	if r.Completed != 32 || r.Requested != 32 {
		t.Fatalf("fixed-base trials %d", r.Completed)
	}
	for _, bad := range []BatchParams{
		{AlgorithmID: "sha256", InputLen: 0, Trials: 1, Mode: ModeRandom},
		{AlgorithmID: "sha256", InputLen: 4097, Trials: 1, Mode: ModeRandom},
		{AlgorithmID: "sha256", InputLen: 4, Trials: 0, Mode: ModeRandom},
		{AlgorithmID: "sha256", InputLen: 4, Trials: 100001, Mode: ModeRandom},
		{AlgorithmID: "nope", InputLen: 4, Trials: 1, Mode: ModeRandom},
	} {
		if _, err := RunBatch(context.Background(), bad, nil); err == nil {
			t.Errorf("accepted %+v", bad)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r, err := RunBatch(ctx, BatchParams{AlgorithmID: "sha256", InputLen: 32, Trials: 1000, Mode: ModeRandom}, nil)
	if err == nil || !r.Partial || r.Completed != 0 {
		t.Fatal("cancel must yield partial result")
	}
}

func TestRandBelowUniformRange(t *testing.T) {
	r := NewRand(9)
	seen := make([]int, 7)
	for i := 0; i < 7000; i++ {
		seen[r.Below(7)]++
	}
	for k, c := range seen {
		if c < 800 || c > 1200 {
			t.Fatalf("bucket %d count %d", k, c)
		}
	}
	// Stream stability: fixed seed yields fixed first value (guards method drift).
	g := NewRand(42)
	if a, b := g.pcg.Uint64(), g.pcg.Uint64(); a != 8375123303004223536 || b != 17942726603278046784 {
		t.Fatalf("hashlab-pcg-v1 stream changed: %d %d", a, b)
	}
}
