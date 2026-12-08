# Third-Party Notices

HashLab's production binary embeds compiled frontend assets and Go packages. Development-only test and build tools are not shipped in `HashLab.exe`.

## Go dependencies (`go.mod`)

| Module | Version | License | Source |
|---|---|---|---|
| `github.com/wailsapp/wails/v2` | `v2.17.1` | MIT | https://github.com/wailsapp/wails |
| `github.com/zeebo/blake3` | `v0.2.4` | CC0-1.0 | https://github.com/zeebo/blake3 |
| `golang.org/x/crypto` | `v0.60.0` | BSD-3-Clause | https://pkg.go.dev/golang.org/x/crypto |
| `golang.org/x/sys` | `v0.50.0` | BSD-3-Clause | https://pkg.go.dev/golang.org/x/sys |

Transitive Go dependencies are recorded in `go.mod` and `go.sum`.

## Frontend devDependencies (`frontend/package.json`)

Used only during frontend typechecking, testing, and bundling:

| Package | Version | License | Source |
|---|---|---|---|
| `typescript` | `5.9.3` | Apache-2.0 | https://github.com/microsoft/TypeScript |
| `vite` | `8.4.1` | MIT | https://github.com/vitejs/vite |
| `vitest` | `5.1.2` | MIT | https://github.com/vitest-dev/vitest |
| `happy-dom` | `21.0.4` | MIT | https://github.com/capricorn86/happy-dom |
