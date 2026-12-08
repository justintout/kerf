VERSION ?= $(shell date -u +%Y.%-m.0)
LDFLAGS := -s -w -X github.com/justintout/kerf/internal/cli.Version=$(VERSION)
DIST := dist

.PHONY: all build build-wayland build-windows build-macos test bench vet clean

all: build

## Build native binary for the current OS (stripped & fast)
build:
	@mkdir -p $(DIST)
	go build -trimpath -ldflags="$(LDFLAGS)" -o $(DIST)/kerf ./cmd/kerf

## Build pure Wayland-only Linux binary (no X11 dependencies)
build-wayland:
	@mkdir -p $(DIST)
	go build -trimpath -tags nox11 -ldflags="$(LDFLAGS)" -o $(DIST)/kerf-wayland ./cmd/kerf

## Cross-compile pure-Go Windows GUI binary (CGO_ENABLED=0, works from Linux/macOS/Windows)
build-windows:
	@mkdir -p $(DIST)
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -ldflags="$(LDFLAGS) -H windowsgui" -o $(DIST)/kerf.exe ./cmd/kerf

## Build macOS Kerf.app bundle (run on macOS)
build-macos:
	VERSION=$(VERSION) OUT_DIR=$(DIST) bash packaging/macos/build-app.sh

## Run all core unit tests (pure Go, no display server required)
test:
	go test -v ./internal/cli ./internal/config ./internal/doc ./internal/highlight ./internal/ipc ./internal/mermaid ./internal/platform ./internal/watch

## Run parse & layout benchmarks
bench:
	go test -bench=. -benchmem ./internal/doc ./internal/mermaid

## Vet all packages (uses pure-Go Windows target to check UI without Linux C headers if absent)
vet:
	GOOS=windows GOARCH=amd64 CGO_ENABLED=0 go vet ./...

clean:
	rm -rf $(DIST)
