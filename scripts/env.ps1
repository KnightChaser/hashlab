# Dot-source this script to use the pinned Go toolchain without a system-wide install.
#   . .\scripts\env.ps1
# The toolchain is obtained once with:
#   $env:GOTOOLCHAIN='local'; go mod download golang.org/toolchain@v0.0.1-go1.27.4.windows-amd64
$ErrorActionPreference = 'Stop'
$goVersion = 'go1.27.4'
$modCache = (& go env GOMODCACHE)
$toolRoot = Join-Path $modCache "golang.org\toolchain@v0.0.1-$goVersion.windows-amd64"
if (Test-Path (Join-Path $toolRoot 'bin\go.exe')) {
    $env:GOROOT = $toolRoot
    $env:PATH = (Join-Path $toolRoot 'bin') + ';' + $env:PATH
}
$env:GOTOOLCHAIN = 'local'
$env:GOBIN = Join-Path $env:USERPROFILE 'go\bin'
if (-not (Test-Path $env:GOBIN)) { New-Item -ItemType Directory -Path $env:GOBIN | Out-Null }
$env:PATH = $env:GOBIN + ';' + $env:PATH
$env:CGO_ENABLED = '0'
