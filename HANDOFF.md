# Codex handoff: runs

## Assignment

Implement the first proof of concept for runs, a
cross-platform Go CLI that executes existing IDE run
configurations without an IDE.

Read AGENTS.md, SPEC.md, ARCHITECTURE.md,
IMPLEMENTATION.md and RESEARCH.md before coding.

## Context

The project follows research into post-IDE Java and
Kotlin development workflows.

The key finding is that existing run configurations
contain useful execution intent, but there is no
universal interoperable format.

The project should bridge existing formats rather than
introduce another configuration language.

## Immediate objective

Build a working end-to-end vertical slice:

    IntelliJ Application XML
        -> normalized RunSpec
        -> static execution plan
        -> trusted Gradle resolution
        -> native JVM launch

A real Java application must run without IntelliJ.

Then validate Kotlin and multi-module Gradle projects.

## Initial CLI

    runs list
    runs list --json
    runs show Example
    runs show Example --json
    runs plan Example --json
    runs run Example --trust
    runs doctor

## Implementation order

Follow IMPLEMENTATION.md.

Start with Milestone 1A, continue through 1B and 1C.

Do not spend the first iteration implementing every
adapter or building speculative infrastructure.

The first useful result is a real JVM launch from an
existing IntelliJ Application configuration.

## Required demonstration

Create a Gradle fixture whose application prints:

- Its program arguments.
- A configured JVM system property.
- A configured environment variable.
- Its working directory.
- A resource loaded from the runtime classpath.

Verify that the observed values match the IntelliJ
configuration.

Include a fixture that exits with status 42.

Demonstrate that runs propagates that exit code.

## Security demonstration

Create a test wrapper that records whether it has
been invoked.

Verify that list, show, plan and doctor do not invoke it.

Verify that run without --trust does not invoke it.

Do not execute arbitrary third-party repositories
during initial development.

## Definition of done for the first iteration

- Go project initialized.
- CLI builds.
- Shared IntelliJ XML discovery works.
- Stable IDs and diagnostics work.
- JSON output works.
- Static planning works.
- Trust enforcement works.
- Real Gradle-backed Java launch works.
- Automated tests pass.
- README contains a reproducible demonstration.
- Remaining compatibility limitations are documented.

If the available environment prevents a real Gradle
integration test, report the blocker explicitly.

Do not replace a real integration test with a mock and
claim the end-to-end objective is complete.

## Decisions already made

- Go implementation.
- IntelliJ-first interoperability.
- Wrapper-first execution.
- Gradle-backed Application runtime resolution.
- Static plans with deferred resolution.
- Invocation-scoped trust.
- No new user-facing configuration format.
- JSON for inspection and planning.
- DAP, LSP, Eclipse and VS Code deferred.

## Decisions delegated to the implementing agent

- Exact Go package layout.
- Minimal CLI parsing implementation.
- Supported initial Gradle versions.
- Exact Gradle probe implementation.
- Test fixture implementation.
- Internal model refinements.

Document decisions that materially affect the public
interface, security model or compatibility.

## Final report expected from Codex

Provide:

1. Implemented functionality.
2. Files created or modified.
3. Commands required to build and demonstrate runs.
4. Tests executed and their results.
5. Platforms actually tested.
6. Known limitations.
7. Deviations from SPEC.md.
8. Recommended next implementation step.

## Initial Codex prompt

Read AGENTS.md, HANDOFF.md and all referenced documents.
Inspect the current repository and implement milestones
1A through 1C of runs.

Prioritize a real end-to-end Gradle-backed Java
Application launch from an IntelliJ run configuration.

Implement automated tests and run them. Do not expand
the scope into deferred integrations. Do not silently
approximate unsupported execution semantics.

Work autonomously within the specification. Report
blockers, material design deviations and unverified
assumptions explicitly.
