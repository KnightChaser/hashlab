# HashLab Manifest Format & Verification

## Export format

HashLab writes consolidated manifests and per-file sidecars in **GNU untagged binary-mode** format:

```text
<lowercase-hex-digest> *<relative/path>
```

- **Separator:** Exactly one ASCII space (`0x20`) followed by `*` (`0x2A`).
- **Paths:** Relative to the selected source root, using `/` separators.
- **Encoding:** UTF-8 without BOM, LF (`\n`) line endings, trailing newline for non-empty manifests.
- **Ordering:** Sorted deterministically by slash-normalized relative path (ordinal UTF-8 bytes).
- **Consolidated filenames:** `SHA256SUMS.sha256`, `SHA512SUMS.sha512`, or `<ALG>SUMS.<ext>`.
- **Per-file sidecars:** `<filename>.<ext>` (e.g., `document.pdf.sha256`), appended to the full filename.

## Import & parsing rules

- Accepts GNU binary mode (`digest *path`) and GNU text mode (`digest  path`), CRLF or LF line endings, and optional UTF-8 BOM.
- Supports GNU leading `\` escaped filenames (`\\`, `\n`, `\r`).
- Preserves spaces in filenames; does not trim filenames.
- Rejects malformed lines, invalid hex lengths, conflicting duplicate entries, and unsafe paths:
  - Absolute paths, drive letters (`C:\`), UNC paths (`\\server\share`)
  - Windows device names (`NUL`, `CON`, `PRN`, `AUX`, `COM1`–`COM9`, `LPT1`–`LPT9`)
  - Alternate Data Streams (`:`), `..` traversal, trailing dots/spaces, and reparse points/junctions.

## Publication & verification semantics

- **Strict publication (default):** If any file fails, is unreadable, or changes during read, no final manifest is published. Users may explicitly export a `.partial` manifest and error report.
- **Atomic writes:** Manifests are written to same-directory unique temporary files, flushed, closed, and atomically replaced.
- **Verification categories:** `MATCH`, `MISMATCH`, `MISSING`, `UNREADABLE`, `CHANGED_DURING_READ`, `INVALID_ENTRY`, `SKIPPED`, `CANCELLED`, and optional `EXTRA`.
- **Aggregate result:** `PASS` only when all valid entries match, no malformed/missing/unreadable entries exist, and the job was not cancelled.
