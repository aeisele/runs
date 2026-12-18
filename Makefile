# Short names for the go and script commands. Nothing requires make.
.DEFAULT_GOAL := build
.PHONY: build install fmt check test race terminal integration-offline integration release clean

build:
	go build -o runs ./cmd/runs

install:
	go install ./cmd/runs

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
