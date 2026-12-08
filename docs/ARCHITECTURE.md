# HashLab Architecture

HashLab is structured as a modular monolith with a GUI-independent Go core (`internal/*`), a narrowly scoped Wails v2 RPC facade (`app.go`), and a Vanilla TypeScript + Vite frontend (`frontend/src/`).

## Backend (`internal/`)

- `internal/hashing` — Algorithm registry (16 algorithms: MD5, SHA-1, SHA-224/256/384/512, SHA-512/224, SHA-512/256, SHA3-224/256/384/512, BLAKE2b-256/512, BLAKE2s-256, BLAKE3-256), single-pass `HashReader` streaming engine, and UTF-8/Hex/Base64 input decoding.
- `internal/filesystem` — Windows handle-based file opening, reparse-point/junction rejection, root containment checks, deterministic scan enumeration, and before/after file stability checks.
- `internal/manifest` — GNU binary/text checksum formatting, strict parser with path-traversal/device-name rejection, and same-directory atomic temp-file publishing.
- `internal/integrity` — Orchestration for multi-file hashing, folder scan/generate, strict/partial manifest publishing, verification, and CSV/TSV/JSON export (with CSV formula-injection neutralization).
- `internal/avalanche` — Single-bit flip / manual comparison and seeded PRNG (`hashlab-pcg-v1`) batch experiments with binomial reference calculations.
- `internal/benchmark` — Streaming throughput, short-message latency, and read-only file end-to-end throughput with deterministic algorithm rotation and warm-up separation.
- `internal/jobs` — Bounded worker pool, 8-state lifecycle (`queued`, `scanning`, `running`, `cancelling`, `completed`, `completed_with_errors`, `cancelled`, `failed`), immutable terminal states, throttled progress snapshots, context cancellation, and result paging.
- `internal/storage` — Atomic JSON persistence for settings and opt-in history, schema versioning, corrupt-file preservation, and scoped temp-file cleanup.
- `internal/dto` — Versioned request/response structs shared across the Wails boundary.

## Wails Boundary (`app.go`, `main.go`)

- **Path grants:** `app.go` never exposes generic `ReadFile`, `WriteFile`, or shell execution. File and folder paths are accepted only if granted in the current session via a native dialog or OS file drop.
- **64-bit counters:** Byte counts are serialized as decimal strings over the JS bridge and parsed with `BigInt` on the frontend.
- **Single heavy job:** Heavy jobs (Files, Folder, Verify, Avalanche batch, Benchmark) are coordinated so benchmarks and heavy I/O do not contend.

## Frontend (`frontend/src/`)

- **Entry & shell:** `main.ts` boots settings, `JobTracker`, and `Shell` (`shell.ts`), mounting all 8 workspaces (`views/*.ts`) and preserving in-session state across tab switches.
- **Security:** Production builds inject a strict `Content-Security-Policy` via `vite.config.ts` (`default-src 'none'`, `script-src 'self'`, `style-src 'self'`). All DOM updates use `textContent` via `dom.ts` (`h`/`replace`), with zero `innerHTML` or `eval`.
- **Styling:** `styles/tokens.css`, `styles/layout.css`, and `styles/components.css` implement dark/light themes, `:focus-visible` outlines, and `prefers-reduced-motion` support.
