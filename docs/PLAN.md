# HashLab implementation plan

Source of truth: `HashLab-Specification.md` Rev 1.0 (2026-12-06).

## Environment findings (2026-12-06)

| Item | Found | Action |
|---|---|---|
| OS | Windows 11 Pro 10.0.26200, i9-12900H | target host |
| System Go | 1.21.5 (`C:\Program Files\Go`) | too old (spec ≥1.24, `crypto/sha3` needs 1.24); use Go toolchain module `go1.27.4` downloaded to the user module cache via `GOTOOLCHAIN` (no system-wide install) |
| Node / npm | 22.16.0 / 10.9.2 | OK |
| Wails CLI | absent | `go install github.com/wailsapp/wails/v2/cmd/wails@v2.17.1` into a user `GOBIN` |
| WebView2 | 158.0.4370.61 | present |
| C toolchain | TDM-GCC / MinGW present on PATH | **not used**; all builds use `CGO_ENABLED=0` |
| Repo | `.gitignore` + initial commit only | project created at repository root |

## Milestones

| # | Scope | Gate |
|---|---|---|
| M1 | toolchain, Wails skeleton, algorithm registry, `HashReader`, KAT tests, frontend shell (sidebar/header/status bar, tokens) | `go test ./...`, `npm run typecheck`, `wails build` |
| M2 | Text workspace (debounce, latest-wins, hex/base64 input), jobs framework (states, progress throttle, cancel, snapshots, paging), Files workspace (dialog + drop, stability checks, export, sidecars) | unit tests + build |
| M3 | filesystem scan (filters, reparse skip, ordering), manifest format (write/parse/escape/path safety), atomic publishing, Folder workspace, Verify workspace (digest / sidecar / manifest) | fixtures + path-traversal tests |
| M4 | Avalanche single + batch (seeded PRNG, histogram, binomial ref, per-bit frequencies), Benchmark memory + file | statistics/units tests, smoke run |
| M5 | Settings + history storage (atomic JSON, schema, corrupt preservation), themes, accessibility, shortcuts, polish | Vitest + Go tests |
| M6 | release build, SHA-256 of EXE, ZIP, README, ARCHITECTURE, MANIFEST_FORMAT, QA_REPORT, THIRD_PARTY_NOTICES | build + smoke checklist |

Each milestone is committed separately (local commits only, no push).

The requirement-to-test checklist is maintained in `docs/QA_REPORT.md`.
