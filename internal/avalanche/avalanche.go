// Package avalanche implements single and batch avalanche experiments:
// controlled bit flips, digest Hamming distance, descriptive statistics and
// the ideal Binomial(n, 0.5) reference model.
package avalanche

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"math"
	"math/bits"
	"math/rand/v2"

	"github.com/KnightChaser/hashlab/internal/hashing"
)

// PRNGMethod identifies the deterministic generator and its exact use.
// See docs/ARCHITECTURE.md. Not suitable for secrets.
const PRNGMethod = "hashlab-pcg-v1: math/rand/v2 PCG(seed, seed XOR 0x9E3779B97F4A7C15); bytes from Uint64 little-endian; bounded draws by Lemire multiply-shift with rejection"

const pcgSeq = 0x9E3779B97F4A7C15

// Limits for batch experiments.
const (
	MinInputLen = 1
	MaxInputLen = 4096
	MinTrials   = 1
	MaxTrials   = 100000
)

// Rand is the documented deterministic generator.
type Rand struct{ pcg *rand.PCG }

// NewRand seeds the generator.
func NewRand(seed uint64) *Rand { return &Rand{pcg: rand.NewPCG(seed, seed^pcgSeq)} }

// Fill writes pseudo-random bytes into b.
func (r *Rand) Fill(b []byte) {
	var tmp [8]byte
	for i := 0; i < len(b); i += 8 {
		binary.LittleEndian.PutUint64(tmp[:], r.pcg.Uint64())
		copy(b[i:], tmp[:])
	}
}

// Below returns a uniform integer in [0, n) using Lemire's method.
func (r *Rand) Below(n uint64) uint64 {
	if n == 0 {
		panic("avalanche: Below(0)")
	}
	hi, lo := bits.Mul64(r.pcg.Uint64(), n)
	if lo < n {
		thresh := -n % n
		for lo < thresh {
			hi, lo = bits.Mul64(r.pcg.Uint64(), n)
		}
	}
	return hi
}

// FlipBit returns a copy of data with bit bitIdx (0 = least significant)
// of byte byteIdx inverted.
func FlipBit(data []byte, byteIdx, bitIdx int) ([]byte, error) {
	if len(data) == 0 {
		return nil, errors.New("single-bit flip requires non-empty input")
	}
	if byteIdx < 0 || byteIdx >= len(data) {
		return nil, fmt.Errorf("byte index must be between 0 and %d", len(data)-1)
	}
	if bitIdx < 0 || bitIdx > 7 {
		return nil, errors.New("bit index must be between 0 (LSB) and 7 (MSB)")
	}
	out := append([]byte(nil), data...)
	out[byteIdx] ^= 1 << uint(bitIdx)
	return out, nil
}

// Hamming returns popcount(a XOR b) and the XOR mask; lengths must match.
func Hamming(a, b []byte) (int, []byte, error) {
	if len(a) != len(b) {
		return 0, nil, errors.New("length mismatch")
	}
	x := make([]byte, len(a))
	d := 0
	for i := range a {
		x[i] = a[i] ^ b[i]
		d += bits.OnesCount8(x[i])
	}
	return d, x, nil
}

// Single is one comparison of two inputs.
type Single struct {
	AlgorithmID    string  `json:"algorithmId"`
	DigestBits     int     `json:"digestBits"`
	InputA         string  `json:"inputAHex"`
	InputB         string  `json:"inputBHex"`
	LenA           int     `json:"lenA"`
	LenB           int     `json:"lenB"`
	InputDistance  int     `json:"inputDistance"` // -1 when lengths differ (N/A)
	DigestA        string  `json:"digestA"`
	DigestB        string  `json:"digestB"`
	XOR            string  `json:"xor"`
	Distance       int     `json:"distance"`
	Percent        float64 `json:"percent"`
	SingleBitTrial bool    `json:"singleBitTrial"`
}

// Compare hashes a and b and computes digest distance.
func Compare(a hashing.Algorithm, inA, inB []byte) Single {
	da, db := hashing.Sum(a, inA), hashing.Sum(a, inB)
	d, x, _ := Hamming(da, db)
	s := Single{
		AlgorithmID: a.ID, DigestBits: a.DigestBits(), LenA: len(inA), LenB: len(inB), InputDistance: -1,
		InputA: hexs(inA), InputB: hexs(inB), DigestA: hexs(da), DigestB: hexs(db), XOR: hexs(x),
		Distance: d, Percent: 100 * float64(d) / float64(a.DigestBits()),
	}
	if len(inA) == len(inB) {
		s.InputDistance, _, _ = Hamming(inA, inB)
		s.SingleBitTrial = s.InputDistance == 1
	}
	return s
}

func hexs(b []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(b)*2)
	for i, c := range b {
		out[2*i], out[2*i+1] = digits[c>>4], digits[c&15]
	}
	return string(out)
}

// BinomialPMF returns P(Binomial(n, 0.5) = k) for k = 0..n using log-space
// arithmetic (no factorial overflow).
func BinomialPMF(n int) []float64 {
	p := make([]float64, n+1)
	ln2n := float64(n) * math.Ln2
	lgN, _ := math.Lgamma(float64(n + 1))
	for k := 0; k <= n; k++ {
		a, _ := math.Lgamma(float64(k + 1))
		b, _ := math.Lgamma(float64(n - k + 1))
		p[k] = math.Exp(lgN - a - b - ln2n)
	}
	return p
}

// BatchParams configures a batch experiment.
type BatchParams struct {
	AlgorithmID string `json:"algorithmId"`
	InputLen    int    `json:"inputLen"`
	Trials      int    `json:"trials"`
	Seed        uint64 `json:"-"`
	SeedText    string `json:"seed"`
	Mode        string `json:"mode"` // random | fixed-base
}

// Mode values.
const (
	ModeRandom    = "random"
	ModeFixedBase = "fixed-base"
)

// Validate checks parameter bounds. In fixed-base mode Trials is derived
// (every input bit flipped once).
func (p *BatchParams) Validate() (hashing.Algorithm, error) {
	a, ok := hashing.Lookup(p.AlgorithmID)
	if !ok {
		return a, errors.New("unknown algorithm")
	}
	if p.InputLen < MinInputLen || p.InputLen > MaxInputLen {
		return a, fmt.Errorf("input length must be %d–%d bytes", MinInputLen, MaxInputLen)
	}
	switch p.Mode {
	case ModeRandom:
		if p.Trials < MinTrials || p.Trials > MaxTrials {
			return a, fmt.Errorf("trials must be %d–%d", MinTrials, MaxTrials)
		}
	case ModeFixedBase:
		p.Trials = p.InputLen * 8
	default:
		return a, fmt.Errorf("unknown mode %q", p.Mode)
	}
	return a, nil
}

// BatchResult holds metrics. Fields are descriptive, not proofs.
type BatchResult struct {
	Params         BatchParams `json:"params"`
	Method         string      `json:"prngMethod"`
	DigestBits     int         `json:"digestBits"`
	Requested      int         `json:"requested"`
	Completed      int         `json:"completed"`
	Partial        bool        `json:"partial"`
	Mean           float64     `json:"mean"`
	SD             *float64    `json:"sd"` // nil when N < 2 (undefined)
	Min            int         `json:"min"`
	Max            int         `json:"max"`
	MeanPercent    float64     `json:"meanPercent"`
	Histogram      []int64     `json:"histogram"`
	Expected       []float64   `json:"expected"` // N * P(Binomial(n,0.5)=k)
	IdealMean      float64     `json:"idealMean"`
	IdealSD        float64     `json:"idealSD"`
	BitFlips       []int64     `json:"bitFlips"` // per output bit, MSB-first index
	BitMAD         float64     `json:"bitMeanAbsDeviation"`
	BitMaxDev      float64     `json:"bitMaxDeviation"`
	BitMaxDevIndex int         `json:"bitMaxDeviationIndex"`
}

// RunBatch executes a batch. progress receives completed trial counts
// (throttling is the caller's job). On cancellation it returns the partial
// result together with ctx.Err().
func RunBatch(ctx context.Context, p BatchParams, progress func(done int)) (*BatchResult, error) {
	a, err := p.Validate()
	if err != nil {
		return nil, err
	}
	n := a.DigestBits()
	r := NewRand(p.Seed)
	res := &BatchResult{Params: p, Method: PRNGMethod, DigestBits: n, Requested: p.Trials,
		Histogram: make([]int64, n+1), BitFlips: make([]int64, n), Min: -1,
		IdealMean: float64(n) / 2, IdealSD: math.Sqrt(float64(n)) / 2}
	base := make([]byte, p.InputLen)
	mut := make([]byte, p.InputLen)
	if p.Mode == ModeFixedBase {
		r.Fill(base)
	}
	h := a.New()
	da := make([]byte, 0, a.DigestBytes)
	db := make([]byte, 0, a.DigestBytes)
	var sum, sumSq float64
	totalBits := uint64(p.InputLen) * 8
	var runErr error
	for t := 0; t < p.Trials; t++ {
		if t%64 == 0 {
			if err := ctx.Err(); err != nil {
				runErr = err
				break
			}
			if progress != nil {
				progress(t)
			}
		}
		var pos uint64
		if p.Mode == ModeFixedBase {
			pos = uint64(t)
		} else {
			r.Fill(base)
			pos = r.Below(totalBits)
		}
		copy(mut, base)
		mut[pos/8] ^= 1 << (pos % 8)
		h.Reset()
		h.Write(base)
		da = h.Sum(da[:0])
		h.Reset()
		h.Write(mut)
		db = h.Sum(db[:0])
		d := 0
		for i := range da {
			x := da[i] ^ db[i]
			d += bits.OnesCount8(x)
			for x != 0 {
				hb := 7 - bits.TrailingZeros8(x)
				res.BitFlips[i*8+hb]++
				x &= x - 1
			}
		}
		res.Histogram[d]++
		if res.Min < 0 || d < res.Min {
			res.Min = d
		}
		if d > res.Max {
			res.Max = d
		}
		fd := float64(d)
		sum += fd
		sumSq += fd * fd
		res.Completed++
	}
	N := res.Completed
	res.Partial = N < p.Trials
	if N > 0 {
		res.Mean = sum / float64(N)
		res.MeanPercent = 100 * res.Mean / float64(n)
		if N > 1 {
			v := (sumSq - float64(N)*res.Mean*res.Mean) / float64(N-1)
			if v < 0 {
				v = 0
			}
			sd := math.Sqrt(v)
			res.SD = &sd
		}
		for i, c := range res.BitFlips {
			dev := math.Abs(float64(c)/float64(N) - 0.5)
			res.BitMAD += dev
			if dev > res.BitMaxDev {
				res.BitMaxDev, res.BitMaxDevIndex = dev, i
			}
		}
		res.BitMAD /= float64(n)
	} else {
		res.Min = 0
	}
	pmf := BinomialPMF(n)
	res.Expected = make([]float64, n+1)
	for k, pk := range pmf {
		res.Expected[k] = float64(N) * pk
	}
	if progress != nil {
		progress(N)
	}
	return res, runErr
}
