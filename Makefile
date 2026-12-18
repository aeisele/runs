# Short names for the go and script commands. Nothing requires make.
.DEFAULT_GOAL := build
.PHONY: build install install-local uninstall-local fmt check test race terminal nvim integration-offline integration release clean

# Where install-local puts the executable. Override with make PREFIX=/some/dir.
PREFIX = $(HOME)/.local
BINDIR = $(PREFIX)/bin

build:
	go build -o runs ./cmd/runs

install:
	go install ./cmd/runs

# For Linux and macOS. Needs no root and never edits shell startup files.
install-local: build
	install -d "$(BINDIR)"
	install -m 755 runs "$(BINDIR)/runs"
	@case ":$$PATH:" in *":$(BINDIR):"*) ;; *) echo "Note: $(BINDIR) is not on PATH." >&2 ;; esac

uninstall-local:
	rm -f "$(BINDIR)/runs"

fmt:
	gofmt -w cmd internal

check:
	@files=$$(gofmt -l cmd internal) && test -z "$$files" || { echo "Run make fmt:" $$files >&2; exit 1; }
	go vet ./...
	go test ./...

test:
	go test ./...

race:
	go test -race ./...

# Needs Python 3 and a Unix pseudo-terminal.
terminal: build
	python3 scripts/test-terminal.py ./runs

# Needs Neovim 0.11 or newer. With RUNS_GRADLE_TEST=1 also Gradle and JDK 21.
nvim: build
	nvim -l scripts/test-nvim.lua ./runs

# Needs Gradle and JDK 21.
integration-offline:
	RUNS_GRADLE_TEST=1 RUNS_INTEGRATION=0 go test -count=1 -v ./cmd/runs

# Also needs Maven. Downloads dependencies.
integration:
	RUNS_GRADLE_TEST=1 RUNS_INTEGRATION=1 go test -timeout 15m -count=1 -v ./cmd/runs

release:
	scripts/build-release

clean:
	rm -f runs runs.exe
	rm -rf dist
