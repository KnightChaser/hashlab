# HashLab

**HashLab** (`v1.0.0`) is an offline Windows 11 x64 desktop workbench for cryptographic hashing, directory checksum manifest generation and verification, avalanche experiments, and local throughput benchmarking.

## Workspaces

1. **Text** — Live or manual hashing of UTF-8 text (with explicit LF/CRLF options), Hex bytes, or Base64 input across multiple algorithms.
2. **Files** — Multi-file single-pass streaming hashing with native file selection, OS drag-and-drop, stability checks, CSV/TSV/JSON export, and explicit per-file sidecar creation.
3. **Folder** — Scan-first directory manifest generation (`SHA256SUMS.sha256`, `SHA512SUMS.sha512`, or per-file sidecars) with deterministic UTF-8 path ordering and strict/atomic publishing.
4. **Verify** — Verify expected digests against text/files, sidecars, or folder manifests with root containment and detailed status reporting.
5. **Avalanche** — Single-bit flip and manual comparison bit-grid visualizers, plus reproducible seeded PRNG batch experiments with binomial reference curves.
6. **Benchmark** — In-memory streaming throughput, short-message latency, and read-only file end-to-end throughput measurements.
7. **History** — Opt-in local operation log (disabled by default, stored unencrypted in JSON).
8. **Settings** — Dark/Light/System themes, font and UI scaling, default algorithms, worker count, and history controls.

## Screenshots

### Text Hashing
![Text hashing workspace](docs/screenshots/01-text.jpg)

### File Hashing
![File hashing workspace](docs/screenshots/02-files.jpg)

### Avalanche Laboratory
![Avalanche laboratory workspace](docs/screenshots/05-avalanche.jpg)

### Benchmark
![Benchmark workspace](docs/screenshots/06-benchmark.jpg)

### Settings
![Settings workspace](docs/screenshots/08-settings.png)

## Runtime prerequisite

- **Windows 11 x64** (or Windows 10 x64 with WebView2).
- **Microsoft Edge WebView2 Runtime** must be installed on the host. HashLab does not bundle or silently download WebView2.

## Pinned toolchain & dependencies

| Component | Version |
|---|---|
| Go | `go1.27.4` (loaded via `scripts/env.ps1`) |
| Wails CLI & Module | `v2.17.1` (`github.com/wailsapp/wails/v2`) |
| Node.js / npm | `v22.16.0` / `10.9.2` |
| TypeScript / Vite / Vitest | `5.9.3` / `8.4.1` / `5.1.2` |
| `github.com/zeebo/blake3` | `v0.2.4` |
| `golang.org/x/crypto` | `v0.60.0` |

## Build and test

```powershell
# Load pinned Go toolchain and CGO_ENABLED=0
. .\scripts\env.ps1

# Backend checks
go vet ./...
go test ./...

# Frontend checks
Push-Location frontend
npm ci
npm run typecheck
npm test
npm run build
Pop-Location

# Production Windows binary
$env:CGO_ENABLED = '0'
wails build -platform windows/amd64
```

The compiled executable is written to `build/bin/HashLab.exe`.

## Data storage & portable mode

- **Default:** `%LOCALAPPDATA%\HashLab\` (`settings.json`, `history.json`, and WebView2 user data).
- **Portable mode:** Launch `HashLab.exe -portable` to store settings, history, and WebView2 data in `HashLabData\` beside the executable.

## Security & scope notes

- **Offline:** HashLab makes no network requests, telemetry, or update checks.
- **Not authentication:** Matching a checksum does not prove authenticity unless the expected digest came from a trusted source.
- **Legacy algorithms:** MD5 and SHA-1 are included for compatibility only and are marked legacy (not collision-resistant).
- **History:** Disabled by default; when enabled, entries are stored as unencrypted JSON and deletion is not secure erasure.

## License

Proposed license: `GPL-3.0-or-later` (pending owner confirmation). See [THIRD_PARTY_NOTICES.md](THIRD_PARTY_NOTICES.md) for third-party dependency notices.
