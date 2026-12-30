VERSION ?= $(shell date -u +%Y.%-m.0)
LDFLAGS := -s -w -X github.com/justintout/kerf/internal/cli.Version=$(VERSION)
DIST := dist

.PHONY: all build build-wayland build-windows build-macos test test-ui test-all bench perf perf-headless vet clean

all: build

## Build native binary for the current OS (stripped & fast)
build:
	@mkdir -p $(DIST)
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/kerf ./cmd/kerf

## Build pure Wayland-only Linux binary (no X11 dependencies)
build-wayland:
	@mkdir -p $(DIST)
	go build -trimpath -tags nox11 -ldflags="$(LDFLAGS)" -o $(DIST)/kerf-wayland ./cmd/kerf

## Cross-compile pure-Go Windows GUI + console CLI binaries (CGO_ENABLED=0, works from Linux/macOS/Windows)
build-windows:
	@mkdir -p $(DIST)
	@if [ -f packaging/icon.png ] && [ ! -f cmd/kerf/rsrc_windows_amd64.syso ]; then \
		go run github.com/tc-hib/go-winres@v0.3.3 simply --icon packaging/icon.png --out cmd/kerf/rsrc --arch amd64 2>/dev/null || true; \
	fi
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS) -H windowsgui" -o $(DIST)/kerf.exe ./cmd/kerf
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/kerf.com ./cmd/kerf
	@printf '%s\n' \
		'#!/bin/sh' \
		'dir=$$(CDPATH= cd -- "$$(dirname -- "$$0")" && pwd)' \
		'case ":$${WSLENV:-}:" in' \
		'  *:WSL_DISTRO_NAME:*|*:WSL_DISTRO_NAME/*:*) ;;' \
		'  *) export WSLENV="$${WSLENV:+$$WSLENV:}WSL_DISTRO_NAME" ;;' \
		'esac' \
		'exec "$$dir/kerf.com" "$$@"' > $(DIST)/kerf
	@chmod +x $(DIST)/kerf

## Build macOS Kerf.app bundle (run on macOS)
build-macos:
	VERSION=$(VERSION) OUT_DIR=$(DIST) bash packaging/macos/build-app.sh

## Run all core unit tests (pure Go, no display server required)
test:
	go test -v ./internal/cli ./internal/config ./internal/doc ./internal/highlight ./internal/ipc ./internal/mermaid ./internal/platform ./internal/update ./internal/watch

## Run headless UI layout, truncation, and interaction usability tests
test-ui:
	go test -v ./internal/ui

## Run core + UI usability tests
test-all: test test-ui

## Run parse, layout, and highlight microbenchmarks
bench:
	go test -bench=. -benchmem ./internal/doc ./internal/mermaid ./internal/highlight

## Run full performance budget check (headless + desktop cold start & --reuse IPC)
perf:
	go run scripts/perf.go

## Run CI-safe headless performance budget check (no display required)
perf-headless:
	go run scripts/perf.go -headless

## Vet all packages (uses pure-Go Windows target to check UI without Linux C headers if absent)
vet:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...

clean:
	rm -rf $(DIST)
