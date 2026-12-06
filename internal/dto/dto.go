// Package dto defines versioned request/response types crossing the Wails
// bridge. 64-bit byte counts are decimal strings to remain exact in JS.
package dto

// SchemaVersion of the bridge DTOs.
const SchemaVersion = 1

// Algorithm describes a registry entry for the UI.
type Algorithm struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	DigestBits  int    `json:"digestBits"`
	DigestBytes int    `json:"digestBytes"`
	Family      string `json:"family"`
	Legacy      bool   `json:"legacy"`
	Note        string `json:"note"`
	Library     string `json:"library"`
}

// Digest is one computed digest.
type Digest struct {
	AlgorithmID string `json:"algorithmId"`
	Name        string `json:"name"`
	Bits        int    `json:"bits"`
	Hex         string `json:"hex"`
	Base64      string `json:"base64"`
}

// TextHashRequest hashes interactive input.
type TextHashRequest struct {
	RequestID  int64    `json:"requestId"`
	Input      string   `json:"input"`
	Format     string   `json:"format"`     // utf8 | hex | base64
	LineEnding string   `json:"lineEnding"` // asis | lf | crlf
	Algorithms []string `json:"algorithms"`
}

// TextHashResult is the response to TextHashRequest.
type TextHashResult struct {
	RequestID  int64    `json:"requestId"`
	OK         bool     `json:"ok"`
	Error      string   `json:"error"`
	TooLarge   bool     `json:"tooLarge"`
	Bytes      string   `json:"bytes"`
	Bits       string   `json:"bits"`
	CodePoints int64    `json:"codePoints"`
	Lines      int64    `json:"lines"`
	Encoding   string   `json:"encoding"`
	Digests    []Digest `json:"digests"`
	ElapsedUs  int64    `json:"elapsedUs"`
}

// JobRef identifies a started job.
type JobRef struct {
	JobID string `json:"jobId"`
}

// FileJobRequest starts hashing of selected files.
type FileJobRequest struct {
	Paths      []string `json:"paths"`
	Algorithms []string `json:"algorithms"`
	Workers    int      `json:"workers"`
}

// FileRow is one file in a Files job.
type FileRow struct {
	Index     int      `json:"index"`
	Name      string   `json:"name"`
	Path      string   `json:"path"`
	Size      string   `json:"size"`
	Status    string   `json:"status"` // queued|hashing|ok|changed|failed|cancelled
	BytesDone string   `json:"bytesDone"`
	Digests   []Digest `json:"digests"`
	Error     string   `json:"error"`
	ElapsedMs int64    `json:"elapsedMs"`
	RateBps   float64  `json:"rateBps"`
}

// ResultsPage is a page of job rows.
type ResultsPage struct {
	JobID  string `json:"jobId"`
	Offset int    `json:"offset"`
	Total  int    `json:"total"`
	Rows   []any  `json:"rows"`
}

// FolderScanRequest configures a folder scan / manifest plan.
type FolderScanRequest struct {
	Root                 string   `json:"root"`
	Recursive            bool     `json:"recursive"`
	IncludeGlobs         []string `json:"includeGlobs"`
	ExcludeGlobs         []string `json:"excludeGlobs"`
	IncludeExtensions    []string `json:"includeExtensions"`
	ExcludeExtensions    []string `json:"excludeExtensions"`
	ExcludeHidden        bool     `json:"excludeHidden"`
	ExcludeSystem        bool     `json:"excludeSystem"`
	IncludeChecksumFiles bool     `json:"includeChecksumFiles"`
	Algorithms           []string `json:"algorithms"`
	OutputMode           string   `json:"outputMode"` // consolidated|sidecar|both|report
	DestDir              string   `json:"destDir"`    // "" = root
	Workers              int      `json:"workers"`
}

// PlannedOutput is a file HashLab intends to write.
type PlannedOutput struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"` // manifest|sidecar
	Exists bool   `json:"exists"`
	Error  string `json:"error"`
}

// SkippedItem is a scan exclusion or error.
type SkippedItem struct {
	Rel     string `json:"rel"`
	Reason  string `json:"reason"`
	IsError bool   `json:"isError"`
}

// ScanPlan summarizes a completed scan.
type ScanPlan struct {
	Root           string          `json:"root"`
	DestDir        string          `json:"destDir"`
	DestInsideRoot bool            `json:"destInsideRoot"`
	Files          int             `json:"files"`
	TotalBytes     string          `json:"totalBytes"`
	Directories    int64           `json:"directories"`
	SkippedCount   int             `json:"skippedCount"`
	SkipReasons    map[string]int  `json:"skipReasons"`
	ScanErrors     int             `json:"scanErrors"`
	Algorithms     []string        `json:"algorithms"`
	OutputMode     string          `json:"outputMode"`
	OutputCount    int             `json:"outputCount"`
	OutputsPreview []PlannedOutput `json:"outputsPreview"`
	Conflicts      []PlannedOutput `json:"conflicts"`
	ConflictCount  int             `json:"conflictCount"`
	Blocked        string          `json:"blocked"` // non-empty: generation impossible
}

// FolderGenerateRequest starts hashing of a scanned plan.
type FolderGenerateRequest struct {
	ScanJobID         string `json:"scanJobId"`
	OverwriteApproved bool   `json:"overwriteApproved"`
}

// FolderRow is one file result in a folder job.
type FolderRow struct {
	Index   int      `json:"index"`
	Rel     string   `json:"rel"`
	Size    string   `json:"size"`
	Status  string   `json:"status"` // queued|hashing|ok|changed|failed|cancelled
	Digests []Digest `json:"digests"`
	Error   string   `json:"error"`
}

// PublishReport lists artifacts written by a job.
type PublishReport struct {
	Published bool     `json:"published"`
	Partial   bool     `json:"partial"`
	Reason    string   `json:"reason"`
	Committed []string `json:"committed"`
	Failed    []string `json:"failed"`
	Count     int      `json:"count"`
}

// FolderResult summarizes a generation job.
type FolderResult struct {
	Files     int           `json:"files"`
	OK        int           `json:"ok"`
	Failed    int           `json:"failed"`
	Changed   int           `json:"changed"`
	Cancelled int           `json:"cancelled"`
	Publish   PublishReport `json:"publish"`
}

// ManifestSpec selects a manifest and its algorithm.
type ManifestSpec struct {
	Path      string `json:"path"`
	Algorithm string `json:"algorithm"`
}

// ManifestInfo describes a manifest before verification.
type ManifestInfo struct {
	Path        string      `json:"path"`
	Name        string      `json:"name"`
	Dir         string      `json:"dir"`
	Size        string      `json:"size"`
	Detected    []Algorithm `json:"detected"`   // from file name
	Candidates  []Algorithm `json:"candidates"` // by first-line digest length (ambiguous)
	FirstDigest int         `json:"firstDigestHexLen"`
	Error       string      `json:"error"`
}

// VerifyRequest starts a verification job.
type VerifyRequest struct {
	Mode        string         `json:"mode"` // file | manifest
	Path        string         `json:"path"`
	Algorithm   string         `json:"algorithm"`
	Expected    string         `json:"expected"`
	Manifests   []ManifestSpec `json:"manifests"`
	Root        string         `json:"root"`
	ReportExtra bool           `json:"reportExtra"`
}

// VerifyRow is one verification outcome.
type VerifyRow struct {
	Index       int    `json:"index"`
	Path        string `json:"path"`
	AlgorithmID string `json:"algorithmId"`
	Status      string `json:"status"`
	Expected    string `json:"expected"`
	Actual      string `json:"actual"`
	Detail      string `json:"detail"`
	Manifest    string `json:"manifest"`
	Line        int    `json:"line"`
}

// VerifyResult summarizes a verification job.
type VerifyResult struct {
	Aggregate string         `json:"aggregate"` // PASS|FAIL|EMPTY|CANCELLED
	Counts    map[string]int `json:"counts"`
	Entries   int            `json:"entries"`
	Warnings  []string       `json:"warnings"`
}

// TextVerifyRequest compares text input against an expected digest.
type TextVerifyRequest struct {
	Input      string `json:"input"`
	Format     string `json:"format"`
	LineEnding string `json:"lineEnding"`
	Algorithm  string `json:"algorithm"`
	Expected   string `json:"expected"`
}

// CompareResult is a digest comparison.
type CompareResult struct {
	OK             bool   `json:"ok"`
	Match          bool   `json:"match"`
	Error          string `json:"error"`
	ExpectedHex    string `json:"expectedHex"`
	ActualHex      string `json:"actualHex"`
	ExpectedFormat string `json:"expectedFormat"`
	Bytes          string `json:"bytes"`
}

// SidecarPlan lists sidecars for a Files job.
type SidecarPlan struct {
	Outputs   []PlannedOutput `json:"outputs"`
	Conflicts int             `json:"conflicts"`
	Skipped   int             `json:"skipped"`
}
