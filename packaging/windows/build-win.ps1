param(
    [string]$Version = ("{0}.{1}.0" -f (Get-Date).ToUniversalTime().Year, (Get-Date).ToUniversalTime().Month),
    [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

Write-Host "Building optimized Windows GUI binary (kerf v$Version)..."
if ((Test-Path "packaging\icon.png") -and -not (Test-Path "cmd\kerf\rsrc_windows_amd64.syso")) {
    go run github.com/tc-hib/go-winres@v0.3.3 simply --icon packaging/icon.png --out cmd/kerf/rsrc --arch amd64
}
go build `
    -trimpath `
    -ldflags="-s -w -H windowsgui -X github.com/justintout/kerf/internal/cli.Version=$Version" `
    -o "$OutDir\kerf.exe" `
    ./cmd/kerf

Write-Host "Built $OutDir\kerf.exe"
