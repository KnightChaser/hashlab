package integrity

import (
	"bytes"
	"encoding/csv"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/KnightChaser/hashlab/internal/dto"
	"github.com/KnightChaser/hashlab/internal/hashing"
)

// Table is a format-neutral export.
type Table struct {
	Kind    string
	Headers []string
	Rows    [][]string
	Meta    map[string]any
}

// NeutralizeCell prevents spreadsheet formula injection by prefixing an
// apostrophe to cells starting with =, +, -, @, tab or CR.
func NeutralizeCell(s string) string {
	if s == "" {
		return s
	}
	switch s[0] {
	case '=', '+', '-', '@', '\t', '\r':
		return "'" + s
	}
	return s
}

// Encode renders the table as "csv", "tsv" or "json". raw disables formula
// neutralization for CSV/TSV (the UI labels this mode with a warning).
func (t Table) Encode(format string, raw bool) ([]byte, error) {
	var buf bytes.Buffer
	switch format {
	case "csv":
		w := csv.NewWriter(&buf)
		w.UseCRLF = true
		w.Write(t.Headers)
		for _, r := range t.Rows {
			cells := make([]string, len(r))
			for i, c := range r {
				if raw {
					cells[i] = c
				} else {
					cells[i] = NeutralizeCell(c)
				}
			}
			w.Write(cells)
		}
		w.Flush()
		return buf.Bytes(), w.Error()
	case "tsv":
		clean := func(s string) string {
			s = strings.NewReplacer("\t", " ", "\r", " ", "\n", " ").Replace(s)
			if !raw {
				s = NeutralizeCell(s)
			}
			return s
		}
		for i, h := range t.Headers {
			if i > 0 {
				buf.WriteByte('\t')
			}
			buf.WriteString(clean(h))
		}
		buf.WriteString("\r\n")
		for _, r := range t.Rows {
			for i, c := range r {
				if i > 0 {
					buf.WriteByte('\t')
				}
				buf.WriteString(clean(c))
			}
			buf.WriteString("\r\n")
		}
		return buf.Bytes(), nil
	case "json":
		objs := make([]map[string]string, len(t.Rows))
		for i, r := range t.Rows {
			o := make(map[string]string, len(r))
			for k, h := range t.Headers {
				if k < len(r) {
					o[h] = r[k]
				}
			}
			objs[i] = o
		}
		doc := map[string]any{"tool": "HashLab", "kind": t.Kind, "generatedAt": time.Now().UTC().Format(time.RFC3339), "columns": t.Headers, "rows": objs}
		for k, v := range t.Meta {
			doc[k] = v
		}
		b, err := json.MarshalIndent(doc, "", "  ")
		return append(b, '\n'), err
	}
	return nil, fmt.Errorf("unknown export format %q", format)
}

func algHeaders(algs []hashing.Algorithm) []string {
	h := make([]string, len(algs))
	for i, a := range algs {
		h[i] = a.Name
	}
	return h
}

// FilesTable exports a Files job. Digests appear only for stable, successful rows.
func FilesTable(fj *FileJob) Table {
	t := Table{Kind: "files", Headers: append([]string{"name", "path", "size_bytes", "status"}, algHeaders(fj.Algs)...), Meta: map[string]any{}}
	t.Headers = append(t.Headers, "error")
	for _, r := range fj.Rows() {
		row := []string{r.Name, r.Path, r.Size, r.Status}
		for _, a := range fj.Algs {
			row = append(row, digestFor(r.Digests, a.ID))
		}
		t.Rows = append(t.Rows, append(row, r.Error))
	}
	return t
}

// FolderTable exports a folder generation job (relative paths only).
func FolderTable(g *FolderGen) Table {
	algs := g.Scan.Algs
	t := Table{Kind: "folder", Headers: append([]string{"relative_path", "size_bytes", "status"}, algHeaders(algs)...)}
	t.Headers = append(t.Headers, "error")
	g.mu.Lock()
	res := g.Result
	g.mu.Unlock()
	t.Meta = map[string]any{"root": g.Scan.Root, "outputMode": g.Scan.Req.OutputMode, "publish": res.Publish}
	for _, r := range g.Rows() {
		row := []string{r.Rel, r.Size, r.Status}
		for _, a := range algs {
			row = append(row, digestFor(r.Digests, a.ID))
		}
		t.Rows = append(t.Rows, append(row, r.Error))
	}
	return t
}

// VerifyTable exports verification rows.
func VerifyTable(v *VerifyJob, onlyFailures bool) Table {
	t := Table{Kind: "verify", Headers: []string{"status", "path", "algorithm", "expected", "actual", "manifest", "line", "detail"}}
	v.mu.Lock()
	t.Meta = map[string]any{"aggregate": v.Result.Aggregate, "counts": v.Result.Counts}
	v.mu.Unlock()
	for _, r := range v.Rows() {
		if onlyFailures && (r.Status == VMatch) {
			continue
		}
		line := ""
		if r.Line > 0 {
			line = fmt.Sprint(r.Line)
		}
		t.Rows = append(t.Rows, []string{r.Status, r.Path, r.AlgorithmID, r.Expected, r.Actual, r.Manifest, line, r.Detail})
	}
	return t
}

// DigestsText renders labelled digests for copy/export.
func DigestsText(ds []dto.Digest, upper bool, base64 bool) string {
	var b strings.Builder
	for _, d := range ds {
		v := d.Hex
		if base64 {
			v = d.Base64
		} else if upper {
			v = strings.ToUpper(v)
		}
		fmt.Fprintf(&b, "%s: %s\n", d.Name, v)
	}
	return b.String()
}
