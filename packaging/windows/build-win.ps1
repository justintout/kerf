param(
    [string]$Version = ("{0}.{1}.0" -f (Get-Date).ToUniversalTime().Year, (Get-Date).ToUniversalTime().Month),
    [string]$OutDir = "dist"
)

$ErrorActionPreference = "Stop"
New-Item -ItemType Directory -Force -Path $OutDir | Out-Null

$env:GOOS = "windows"
$env:GOARCH = "amd64"
$env:CGO_ENABLED = "0"

Write-Host "Building optimized Windows GUI and CLI binaries (kerf v$Version)..."
if ((Test-Path "packaging\icon.png") -and -not (Test-Path "cmd\kerf\rsrc_windows_amd64.syso")) {
    go run github.com/tc-hib/go-winres@v0.3.3 simply --icon packaging/icon.png --out cmd/kerf/rsrc --arch amd64
}
go build `
    -trimpath `
    -ldflags="-s -w -H windowsgui -X github.com/justintout/kerf/internal/cli.Version=$Version" `
    -o "$OutDir\kerf.exe" `
    ./cmd/kerf
go build `
    -trimpath `
    -ldflags="-s -w -X github.com/justintout/kerf/internal/cli.Version=$Version" `
    -o "$OutDir\kerf.com" `
    ./cmd/kerf

$wslShim = @(
    '#!/bin/sh',
    'dir=$(CDPATH= cd -- "$(dirname -- "$0")" && pwd)',
    'case ":${WSLENV:-}:" in',
    '  *:WSL_DISTRO_NAME:*|*:WSL_DISTRO_NAME/*:*) ;;',
    '  *) export WSLENV="${WSLENV:+$WSLENV:}WSL_DISTRO_NAME" ;;',
    'esac',
    'exec "$dir/kerf.com" "$@"'
) -join "`n"
$wslShim += "`n"
$resolvedOut = (Resolve-Path $OutDir).Path
[System.IO.File]::WriteAllText((Join-Path $resolvedOut "kerf"), $wslShim, [System.Text.UTF8Encoding]::new($false))

Write-Host "Built $OutDir\kerf.exe, $OutDir\kerf.com, and $OutDir\kerf"
