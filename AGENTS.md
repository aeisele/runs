# Agent instructions: runs

## Mission

Build a shell-native, cross-platform CLI that discovers,
inspects and executes existing IDE run configurations
without requiring an IDE.

Product thesis:
Make existing repository run intent shell-addressable.

The project is called runs.

## Required reading

- SPEC.md: normative product specification.
- ARCHITECTURE.md: technical design.
- IMPLEMENTATION.md: implementation milestones.
- RESEARCH.md: rationale and reference material.
- HANDOFF.md: immediate implementation assignment.

SPEC.md takes precedence over architectural suggestions.
Do not silently resolve contradictory requirements.

## Engineering principles

- Implement in Go.
- Prefer the standard library.
- Minimize external dependencies.
- Produce a standalone native executable.
- Support Linux, macOS and Windows.
- Keep discovery, parsing, normalization, planning,
  resolution and execution independently testable.
- Prefer existing repository configuration over new files.
- Do not introduce a new user-facing configuration format.
- Do not require IntelliJ, Eclipse, VS Code or an LSP server.
- Treat Gradle and Maven as authorities for their builds.
- Never reconstruct dependency graphs by guessing.
- Preserve arguments as arrays, not shell command strings.
- Never silently discard execution-relevant settings.
- Unsupported semantics must produce actionable diagnostics.
- JSON output is a first-class public interface.
- Do not execute repository code during passive discovery.
- Require explicit trust before invoking repository code.
- Never silently install tools.
- Do not log environment values or secrets by default.

## Development workflow

1. Inspect the repository and available toolchain.
2. Implement the smallest end-to-end vertical slice.
3. Add unit and integration tests.
4. Run formatting, tests and static analysis.
5. Document supported and unsupported behavior.
6. Report deviations from the specification.

Use gofmt, go test ./... and go vet ./....

Keep network-dependent integration tests opt-in.
Do not claim platform support solely from cross-compilation.

## Scope discipline

Milestone 1 is IntelliJ-first.

Do not implement DAP, LSP integration, Eclipse support,
VS Code support, remote execution, a GUI, a daemon,
a plugin marketplace or a new task language.

Do not implement speculative abstractions without a
concrete use in the current milestone.
