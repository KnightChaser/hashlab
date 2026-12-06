package hashing

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// Published known-answer values (NIST FIPS 180-4 / FIPS 202 examples,
// RFC 1321, RFC 3174, RFC 7693 Appendix A/B, BLAKE3 official test vectors).
var katEmpty = map[string]string{
	"md5":         "d41d8cd98f00b204e9800998ecf8427e",
	"sha1":        "da39a3ee5e6b4b0d3255bfef95601890afd80709",
	"sha224":      "d14a028c2a3a2bc9476102bb288234c415a2b01f828ea62ac5b3e42f",
	"sha256":      "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855",
	"sha384":      "38b060a751ac96384cd9327eb1b1e36a21fdb71114be07434c0cc7bf63f6e1da274edebfe76f65fbd51ad2f14898b95b",
	"sha512":      "cf83e1357eefb8bdf1542850d66d8007d620e4050b5715dc83f4a921d36ce9ce47d0d13c5d85f2b0ff8318d2877eec2f63b931bd47417a81a538327af927da3e",
	"sha512-224":  "6ed0dd02806fa89e25de060c19d3ac86cabb87d6a0ddd05c333b84f4",
	"sha512-256":  "c672b8d1ef56ed28ab87c3622c5114069bdd3ad7b8f9737498d0c01ecef0967a",
	"sha3-224":    "6b4e03423667dbb73b6e15454f0eb1abd4597f9a1b078e3f5b5a6bc7",
	"sha3-256":    "a7ffc6f8bf1ed76651c14756a061d662f580ff4de43b49fa82d80a4b80f8434a",
	"sha3-384":    "0c63a75b845e4f7d01107d852e4c2485c51a50aaaa94fc61995e71bbee983a2ac3713831264adb47fb6bd1e058d5f004",
	"sha3-512":    "a69f73cca23a9ac5c8b567dc185a756e97c982164fe25859e0d1dcc1475c80a615b2123af1f5f94c11e3e9402c3ac558f500199d95b6d3e301758586281dcd26",
	"blake2b-256": "0e5751c026e543b2e8ab2eb06099daa1d1e5df47778f7787faab45cdf12fe3a8",
	"blake2b-512": "786a02f742015903c6c6fd852552d272912f4740e15847618a86e217f71f5419d25e1031afee585313896444934eb04b903a685b1448b755d56f701afe9be2ce",
	"blake2s-256": "69217a3079908094e11121d042354a7c1f55b6482ca1a51e1b250dfd1ed0eef9",
	"blake3-256":  "af1349b9f5f9a1a6a0404dea36dcc9499bcb25c9adc112b7cc9a93cae41f3262",
}

var katABC = map[string]string{
	"md5":         "900150983cd24fb0d6963f7d28e17f72",
	"sha1":        "a9993e364706816aba3e25717850c26c9cd0d89d",
	"sha224":      "23097d223405d8228642a477bda255b32aadbce4bda0b3f7e36c9da7",
	"sha256":      "ba7816bf8f01cfea414140de5dae2223b00361a396177a9cb410ff61f20015ad",
	"sha384":      "cb00753f45a35e8bb5a03d699ac65007272c32ab0eded1631a8b605a43ff5bed8086072ba1e7cc2358baeca134c825a7",
	"sha512":      "ddaf35a193617abacc417349ae20413112e6fa4e89a97ea20a9eeee64b55d39a2192992a274fc1a836ba3c23a3feebbd454d4423643ce80e2a9ac94fa54ca49f",
	"sha512-224":  "4634270f707b6a54daae7530460842e20e37ed265ceee9a43e8924aa",
	"sha512-256":  "53048e2681941ef99b2e29b76b4c7dabe4c2d0c634fc6d46e0e2f13107e7af23",
	"sha3-224":    "e642824c3f8cf24ad09234ee7d3c766fc9a3a5168d0c94ad73b46fdf",
	"sha3-256":    "3a985da74fe225b2045c172d6bd390bd855f086e3e9d525b46bfe24511431532",
	"sha3-384":    "ec01498288516fc926459f58e2c6ad8df9b473cb0fc08c2596da7cf0e49be4b298d88cea927ac7f539f1edf228376d25",
	"sha3-512":    "b751850b1a57168a5693cd924b6b096e08f621827444f70d884f5d0240d2712e10e116e9192af3c91a7ec57647e3934057340b4cf408d5a56592f8274eec53f0",
	"blake2b-256": "bddd813c634239723171ef3fee98579b94964e3bb1cb3e427262c8c068d52319",
	"blake2b-512": "ba80a53f981c4d0d6a2797b69f12f6e94c212f14685ac4b74b12bb6fdbffa2d17d87c5392aab792dc252d5de4533cc9518d38aa8dbf1925ab92386edd4009923",
	"blake2s-256": "508c5e8c327c14e2e1a72ba34eeb452f37458b209ed63a294d999b4c86675982",
	"blake3-256":  "6437b3ac38465133ffb63b75273a8db548c558465d79db03fd359c6cd5bd9d85",
}

// Multi-block FIPS 180 / FIPS 202 vector: "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq" (448 bits).
const msg448 = "abcdbcdecdefdefgefghfghighijhijkijkljklmklmnlmnomnopnopq"

var kat448 = map[string]string{
	"sha1":     "84983e441c3bd26ebaae4aa1f95129e5e54670f1",
	"sha224":   "75388b16512776cc5dba5da1fd890150b0c6455cb4f58b1952522525",
	"sha256":   "248d6a61d20638b8e5c026930c3e6039a33ce45964ff2167f6ecedd419db06c1",
	"sha384":   "3391fdddfc8dc7393707a65b1b4709397cf8b1d162af05abfe8f450de5f36bc6b0455a8520bc4e6f5fe95b1fe3c8452b",
	"sha512":   "204a8fc6dda82f0a0ced7beb8e08a41657c16ef468b228a8279be331a703c33596fd15c13b1b07f9aa1d3bea57789ca031ad85c7a71dd70354ec631238ca3445",
	"sha3-256": "41c0dba2a9d6240849100376a8235e2c82e1b9998a999e21db32dd97496d3376",
	"sha3-512": "04a371e84ecfb5b8b77cb48610fca8182dd457ce6f326a0fd3d7ec2f1e91636dee691fbe0c985302ba1b0d8dc78c086346b533b49c030d99a27daf1139d6e75e",
}

func hashHex(t *testing.T, id string, data []byte) string {
	t.Helper()
	a, ok := Lookup(id)
	if !ok {
		t.Fatalf("missing algorithm %s", id)
	}
	return hex.EncodeToString(Sum(a, data))
}

func TestRegistryComplete(t *testing.T) {
	want := []string{"md5", "sha1", "sha224", "sha256", "sha384", "sha512", "sha512-224", "sha512-256",
		"sha3-224", "sha3-256", "sha3-384", "sha3-512", "blake2b-256", "blake2b-512", "blake2s-256", "blake3-256"}
	all := All()
	if len(all) != len(want) {
		t.Fatalf("registry has %d entries, want %d", len(all), len(want))
	}
	for i, a := range all {
		if a.ID != want[i] {
			t.Errorf("entry %d = %s, want %s", i, a.ID, want[i])
		}
		h := a.New()
		if h.Size() != a.DigestBytes {
			t.Errorf("%s: hasher size %d != registry %d", a.ID, h.Size(), a.DigestBytes)
		}
		if a.Legacy != (a.ID == "md5" || a.ID == "sha1") {
			t.Errorf("%s: unexpected legacy flag %v", a.ID, a.Legacy)
		}
	}
}

func TestKnownAnswerEmptyAndABC(t *testing.T) {
	for _, a := range All() {
		if got := hashHex(t, a.ID, nil); got != katEmpty[a.ID] {
			t.Errorf("%s(\"\") = %s, want %s", a.ID, got, katEmpty[a.ID])
		}
		if got := hashHex(t, a.ID, []byte("abc")); got != katABC[a.ID] {
			t.Errorf("%s(\"abc\") = %s, want %s", a.ID, got, katABC[a.ID])
		}
		if len(katEmpty[a.ID]) != a.DigestBytes*2 {
			t.Errorf("%s: KAT length mismatch", a.ID)
		}
	}
}

func TestKnownAnswerMultiBlock(t *testing.T) {
	for id, want := range kat448 {
		if got := hashHex(t, id, []byte(msg448)); got != want {
			t.Errorf("%s(448-bit msg) = %s, want %s", id, got, want)
		}
	}
	// One million 'a' (FIPS 180 long message).
	million := bytes.Repeat([]byte("a"), 1000000)
	if got := hashHex(t, "sha256", million); got != "cdc76e5c9914fb9281a1c7e284d73e67f1809a48a497200e046d39ccc7112cd0" {
		t.Errorf("sha256(1M a) = %s", got)
	}
	if got := hashHex(t, "sha1", million); got != "34aa973cd4c4daa4f61eeb2bdbad27316534016f" {
		t.Errorf("sha1(1M a) = %s", got)
	}
}

func TestDistinctVariants(t *testing.T) {
	// SHA-512/256 is not truncated SHA-512; BLAKE2b-256 is not truncated BLAKE2b-512.
	if katEmpty["sha512-256"] == katEmpty["sha512"][:64] {
		t.Fatal("sha512-256 equals truncated sha512")
	}
	if hashHex(t, "blake2b-256", []byte("abc")) == hashHex(t, "blake2b-512", []byte("abc"))[:64] {
		t.Fatal("blake2b-256 equals truncated blake2b-512")
	}
	// SHA3-256 is not Keccak-256 (Keccak-256("") = c5d24601...).
	if hashHex(t, "sha3-256", nil) == "c5d2460186f7233c927e7db2dcc703c0e500b653ca82273b7bfad8045d85a470" {
		t.Fatal("sha3-256 produced the Keccak-256 value")
	}
}

type blake3Vectors struct {
	Cases []struct {
		InputLen int    `json:"input_len"`
		Hash     string `json:"hash"`
	} `json:"cases"`
}

func TestBLAKE3OfficialVectors(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "tests", "fixtures", "blake3_test_vectors.json"))
	if err != nil {
		t.Fatalf("read vectors: %v", err)
	}
	var v blake3Vectors
	if err := json.Unmarshal(raw, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Cases) < 30 {
		t.Fatalf("unexpectedly few cases: %d", len(v.Cases))
	}
	for _, c := range v.Cases {
		in := make([]byte, c.InputLen)
		for i := range in {
			in[i] = byte(i % 251)
		}
		want := c.Hash[:64] // default 32-byte output is the XOF prefix
		if got := hashHex(t, "blake3-256", in); got != want {
			t.Errorf("blake3 len %d = %s, want %s", c.InputLen, got, want)
		}
	}
}

func TestInputByteSemantics(t *testing.T) {
	cases := []struct {
		name, text, format, le string
		want                   []byte
	}{
		{"lf kept", "a\nb", InputUTF8, LineEndingAsIs, []byte("a\nb")},
		{"crlf conversion", "a\nb\n", InputUTF8, LineEndingCRLF, []byte("a\r\nb\r\n")},
		{"crlf to lf", "a\r\nb\rc", InputUTF8, LineEndingLF, []byte("a\nb\nc")},
		{"no trim", "  x \n", InputUTF8, LineEndingAsIs, []byte("  x \n")},
		{"bom preserved as typed", "\ufeffx", InputUTF8, LineEndingAsIs, []byte{0xef, 0xbb, 0xbf, 'x'}},
		{"korean", "한글", InputUTF8, LineEndingAsIs, []byte{0xed, 0x95, 0x9c, 0xea, 0xb8, 0x80}},
		{"hex contiguous", "00ff10", InputHex, "", []byte{0, 0xff, 0x10}},
		{"hex spaced", " 00 FF\n10 ", InputHex, "", []byte{0, 0xff, 0x10}},
		{"hex empty", "", InputHex, "", []byte{}},
		{"base64", "YWJj", InputBase64, "", []byte("abc")},
	}
	for _, c := range cases {
		got, _, err := DecodeInput(c.text, c.format, c.le)
		if err != nil {
			t.Errorf("%s: %v", c.name, err)
			continue
		}
		if !bytes.Equal(got, c.want) {
			t.Errorf("%s: got %x want %x", c.name, got, c.want)
		}
	}
	bad := []struct{ text, format string }{
		{"0", InputHex}, {"0g", InputHex}, {"0 0", InputHex}, {"0x00", InputHex},
		{"YWJ", InputBase64}, {"YW=j", InputBase64}, {"YWJj-", InputBase64},
		{string([]byte{0xff}), InputUTF8},
	}
	for _, b := range bad {
		if _, _, err := DecodeInput(b.text, b.format, ""); err == nil {
			t.Errorf("expected error for %q (%s)", b.text, b.format)
		}
	}
}

func TestInputStats(t *testing.T) {
	_, s, err := DecodeInput("a😀\nb", InputUTF8, "")
	if err != nil {
		t.Fatal(err)
	}
	if s.Bytes != 7 || s.CodePoints != 4 || s.Lines != 2 {
		t.Fatalf("stats = %+v", s)
	}
	_, s, _ = DecodeInput("", InputUTF8, "")
	if s.Bytes != 0 || s.Lines != 0 {
		t.Fatalf("empty stats = %+v", s)
	}
	big := strings.Repeat("a", MaxInteractiveBytes+1)
	if _, _, err := DecodeInput(big, InputUTF8, ""); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("expected ErrTooLarge, got %v", err)
	}
	if _, _, err := DecodeInput(strings.Repeat("a", MaxInteractiveBytes), InputUTF8, ""); err != nil {
		t.Fatalf("exactly 1 MiB should be accepted: %v", err)
	}
}

// countingReader returns data in irregular chunks and counts Read calls.
type chunkReader struct {
	data        []byte
	sizes       []int
	i           int
	reads       int
	err         error // returned together with the final chunk
	withEOFData bool
}

func (c *chunkReader) Read(p []byte) (int, error) {
	c.reads++
	if len(c.data) == 0 {
		return 0, io.EOF
	}
	n := c.sizes[c.i%len(c.sizes)]
	c.i++
	if n > len(p) {
		n = len(p)
	}
	if n > len(c.data) {
		n = len(c.data)
	}
	copy(p, c.data[:n])
	c.data = c.data[n:]
	if c.err != nil && len(c.data) == 0 {
		return n, c.err
	}
	if c.withEOFData && len(c.data) == 0 {
		return n, io.EOF
	}
	return n, nil
}

func TestHashReaderSinglePassAndChunking(t *testing.T) {
	data := make([]byte, 3*DefaultBufferSize+12345)
	for i := range data {
		data[i] = byte(i*7 + i>>8)
	}
	ids := []string{"sha256", "sha512", "blake3-256", "sha256"} // duplicate removed
	for _, eofData := range []bool{false, true} {
		r := &chunkReader{data: data, sizes: []int{1, 4095, 65537, 7, DefaultBufferSize}, withEOFData: eofData}
		var last int64
		d, err := HashReader(context.Background(), r, ids, func(n int64) { last = n })
		if err != nil {
			t.Fatal(err)
		}
		if len(d) != 3 {
			t.Fatalf("expected deduplicated 3 digests, got %d", len(d))
		}
		if last != int64(len(data)) {
			t.Fatalf("progress %d != %d", last, len(data))
		}
		for _, dg := range d {
			a, _ := Lookup(dg.AlgorithmID)
			if !bytes.Equal(dg.Sum, Sum(a, data)) {
				t.Errorf("%s: streamed digest differs from one-shot", dg.AlgorithmID)
			}
		}
	}
	// UI order preserved.
	d, _ := HashReader(context.Background(), bytes.NewReader(nil), []string{"sha512", "md5"}, nil)
	if d[0].AlgorithmID != "sha512" || d[1].AlgorithmID != "md5" {
		t.Fatal("order not preserved")
	}
}

func TestHashReaderErrors(t *testing.T) {
	boom := errors.New("disk gone")
	r := &chunkReader{data: []byte("partial data"), sizes: []int{4}, err: boom}
	d, err := HashReader(context.Background(), r, []string{"sha256"}, nil)
	if !errors.Is(err, boom) || d != nil {
		t.Fatalf("expected read error and no digest, got %v %v", d, err)
	}
	if _, err := HashReader(context.Background(), bytes.NewReader(nil), []string{"sha256", "nope"}, nil); err == nil {
		t.Fatal("unknown id accepted")
	}
	if _, err := HashReader(context.Background(), bytes.NewReader(nil), nil, nil); err == nil {
		t.Fatal("empty selection accepted")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if d, err := HashReader(ctx, bytes.NewReader([]byte("x")), []string{"sha256"}, nil); !errors.Is(err, context.Canceled) || d != nil {
		t.Fatalf("expected cancellation, got %v", err)
	}
	// Cancel mid-stream.
	ctx, cancel = context.WithCancel(context.Background())
	big := &chunkReader{data: make([]byte, 10<<20), sizes: []int{1 << 16}}
	_, err = HashReader(ctx, big, []string{"sha256"}, func(n int64) {
		if n >= 1<<20 {
			cancel()
		}
	})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected mid-stream cancellation, got %v", err)
	}
	if big.reads > 20 {
		t.Fatalf("cancellation not observed promptly: %d reads", big.reads)
	}
}

func TestFreshHashersPerCall(t *testing.T) {
	a := []string{"sha256"}
	d1, _ := HashReader(context.Background(), strings.NewReader("abc"), a, nil)
	d2, _ := HashReader(context.Background(), strings.NewReader("abc"), a, nil)
	if d1[0].Hex() != d2[0].Hex() || d1[0].Hex() != katABC["sha256"] {
		t.Fatal("state leaked between calls")
	}
}

func TestEncodings(t *testing.T) {
	d := Digest{AlgorithmID: "sha256", Sum: mustHex(katABC["sha256"])}
	if d.Base64() != "ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0=" {
		t.Fatalf("base64 = %s", d.Base64())
	}
	a, _ := Lookup("sha256")
	for _, s := range []string{strings.ToUpper(katABC["sha256"]), " " + katABC["sha256"] + "\n", "ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0="} {
		b, _, err := ParseExpected(a, s)
		if err != nil || !Equal(b, d.Sum) {
			t.Errorf("ParseExpected(%q) failed: %v", s, err)
		}
	}
	for _, s := range []string{"", "abc", katABC["sha256"][:62], katABC["sha256"] + "00", "ungWv48Bz+pBQUDeXa4iI7ADYaOWF3qctBD/YfIAFa0", "AAAA"} {
		if _, _, err := ParseExpected(a, s); err == nil {
			t.Errorf("ParseExpected(%q) should fail", s)
		}
	}
	if len(CandidatesForHexLength(64)) != 6 {
		t.Fatalf("64 hex chars should be ambiguous among 6 algorithms, got %d", len(CandidatesForHexLength(64)))
	}
}

func mustHex(s string) []byte {
	b, err := hex.DecodeString(s)
	if err != nil {
		panic(err)
	}
	return b
}

// TestLargeSyntheticStream hashes >4 GiB without storing it. Opt-in: set
// HASHLAB_SLOW_TESTS=1.
func TestLargeSyntheticStream(t *testing.T) {
	if os.Getenv("HASHLAB_SLOW_TESTS") != "1" {
		t.Skip("set HASHLAB_SLOW_TESTS=1 to run the >4 GiB streaming test")
	}
	const size = 4<<30 + 4097
	r := io.LimitReader(zeroReader{}, size)
	d, err := HashReader(context.Background(), r, []string{"sha256"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	// Reference computed independently with Python hashlib (OpenSSL):
	// sha256 of (4 GiB + 4097) zero bytes.
	if d[0].Hex() != "6b8faa741a4eb698ed13c7031c4b96beaed9febbe5616929f9f55b716af55829" {
		t.Fatalf("sha256(4GiB+4097 zeros) = %s", d[0].Hex())
	}
}

type zeroReader struct{}

func (zeroReader) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}
