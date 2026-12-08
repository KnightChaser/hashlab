# HashLab QA Report

**Version:** `1.0.0` (`windows/amd64`, `CGO_ENABLED=0`)  
**Environment:** Windows 11, Go `go1.27.4`, Node.js `v22.16.0`, npm `10.9.2`, Wails CLI `v2.17.1`

## Automated checks

| Check | Command | Outcome | Notes |
|---|---|---|---|
| Go vet | `go vet ./...` | **PASS** | Exit 0 |
| Go unit & integration tests | `go test ./...` | **PASS** | Root package (`app_test.go`) + all 8 `internal/*` test packages (`dto` has no test files) |
| Go race detector | `go test -race .` | **SKIP** | `-race requires cgo; enable cgo by setting CGO_ENABLED=1` (builds use `CGO_ENABLED=0`) |
| TypeScript typecheck | `npx tsc` | **PASS** | Exit 0 |
| Frontend unit tests | `npm test` (`vitest run`) | **PASS** | 5 test files, 17 tests passed (`format`, `live`, `jobs`, `settings`, `components`) |
| Frontend production build | `npm run build` | **PASS** | Emits `dist/index.html` (with CSP), CSS, and JS |
| Wails production build | `wails build -platform windows/amd64` | **PASS** | `build/bin/HashLab.exe` (12,695,552 bytes) |
| Fixture cross-check | `Get-FileHash -Algorithm SHA256` | **PASS** | Verified `tests/fixtures/tree/sub/abc.txt` and `empty.txt` |

## Release binary

- **Artifact:** `build/bin/HashLab.exe`
- **Size:** `12,695,552` bytes
- **SHA-256:** `A726636A9659D2CBAEB9F108EF692619AADEF6F1C9B974E21FDEAFA6A0BC00F6`

## Manual Windows GUI smoke test

Executed by the project owner on `build/bin/HashLab.exe`:

- **Defects identified and resolved during smoke testing:**
  1. `[hidden]` overridden by `display: flex` on views/notices/buttons (`af1aab1`).
  2. Sidebar SVG icons and logomark missing `fill`/`stroke` styling (`af1aab1`).
  3. Avalanche `BitGrid` SVG `<rect>` cells using HTML `background` instead of `fill`/`stroke` (`742a0e1`).
  4. Avalanche batch histogram reference curve missing `fill: none` (`49e4110`).
  5. Replaced default Wails icon with custom HashLab 4×4 bit-grid icon (`e1b9d7f`).
- **Final GUI status:** Owner confirmed all user-facing workspaces and features work properly after fixes.

## Known limitations

- Microsoft Edge WebView2 Runtime is required on the target Windows host.
- Go `-race` was not run because the build targets `CGO_ENABLED=0` without a C toolchain.
- Before/after file stability checks are best-effort detection, not filesystem snapshot isolation.
- Clean-machine testing on a separate standard Windows account without Go/Node installed was not separately executed.
