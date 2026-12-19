# runs: Technical architecture

## 1. Pipeline

    Repository
        |
        v
    Discovery
        |
        v
    Source adapter
        |
        v
    Normalized RunSpec + diagnostics
        |
        v
    Static execution planner
        |
        v
    Launch summary, then confirmation or --batch
        |
        v
    Build-tool resolver
        |
        v
    Concrete process plan
        |
        v
    Native process executor

Discovery, normalization and static planning must be
usable without invoking any external process.

The confirmation gate precedes all repository-code
execution. show renders the same static plan as the launch
summary without passing the gate.

## 2. Suggested repository structure

    cmd/runs/main.go
    internal/
        cli/
        discovery/
        model/
        adapters/
            intellij/
        arguments/
        macros/
        planner/
        resolver/
            gradle/
            maven/
            java/
        process/
        diagnostics/
    testdata/
        intellij/
        gradle-java/
        gradle-kotlin/
        gradle-multimodule/
        maven/
    README.md

Avoid empty packages and unnecessary interfaces.
Create package boundaries as functionality is added.

## 3. Normalized model

Illustrative Go types:

    type RunSpec struct {
        ID             string
        Name           string
        Kind           RunKind
        Source         SourceRef
        ProjectRoot    string
        Module         string
        MainClass      string
        VMArgs         []string
        ProgramArgs    []string
        Env            map[string]string
        InheritEnv     bool
        WorkingDir     string
        JDK            JDKRequirement
        Before         []BeforeStep
        Build          *BuildInvocation
        Diagnostics    []Diagnostic
    }

    type SourceRef struct {
        Format string
        Path   string
        Index  int
    }

    type BuildInvocation struct {
        Tool       string
        ProjectDir string
        Args       []string
    }

Use explicit presence information when absent and
empty values have different source-format semantics.

Internal model fields need not equal public JSON fields.
Use dedicated output DTOs to enforce redaction and
schema stability.

## 4. Adapter responsibilities

An adapter:

- Parses source files.
- Preserves source provenance.
- Recognizes configuration types.
- Normalizes known fields.
- Records unknown execution-relevant fields.
- Produces diagnostics.

An adapter must not:

- Execute commands.
- Resolve build dependencies.
- Choose arbitrary JDKs.
- Perform interactive prompting.
- Hide unsupported semantics.

Use encoding/xml for IntelliJ files.

Capture unknown XML options and elements so that
execution-relevant extensions are not silently lost.

Maintain a small documented allowlist of known
non-execution metadata.

Bound input sizes and reject malformed input.

## 5. Discovery and identifiers

Enumerate recognized directories deterministically.

Use repository-relative paths with normalized slash
separators for public IDs.

Example:

    intellij:.run/server.run.xml#0

The final index identifies a configuration within a file.

Assign a separate zero-based list index when collecting the
decoded configurations across files. The list, doctor, selector
lookup, completion and menu share discovery order. Resolve
numeric selectors against the complete slice before applying
the existing ID and name rules. A menu filters a view of that
slice and selects from the original scan. No persistent index
is needed. Only the picker's workspace toggle repeats root
detection and discovery. It replaces the scan, its static plans
and the root together, and the launch uses the replacement.

Keep terminal detection, presentation and completion in the CLI.
Completion scripts request plain candidates from the executable
and quote them using the shell's completion facilities. Never
source project data. Help and completion bypass the execution
pipeline. Menu choices return to the ordinary show, run or debug
path, including the launch summary and confirmation.

Write human-readable text through a printer that holds the
color and width of one stream. It styles and wraps only on a
terminal. Pass the original streams, not a printer, to child
processes so that they inherit the file descriptors.

Use an alternate terminal screen on stderr with a pure selection
model and bounded rendering. Platform adapters read individual
keys without buffering the child's input. Restore original modes
before returning a selection. Without a usable screen, require
an explicit selector as for redirected streams.

Pass workspace opt-in through root detection, discovery and
completion. Decode only RunManager configurations, carry source
and persistence metadata on the summary and plan, and reuse the
same adapter and confirmation gate for private launches.

Preserve names separately.

If a name matches multiple configurations, return
all matching IDs in the diagnostic.

Do not deduplicate configurations by name.

## 6. Planner

The planner is a pure transformation of:

    RunSpec + local facts + CLI overrides

into:

    Plan + diagnostics

Plan steps may include:

- Resolve Gradle project mapping.
- Resolve JDK.
- Build selected source set.
- Resolve runtime classpath.
- Launch JVM.
- Invoke Gradle tasks.
- Invoke Maven goals.

Static plans contain deferred steps instead of fabricated
classpath or executable values.

The plan is internal. show prints it and run prints it as
the launch summary. One renderer serves both so the user
confirms exactly what show describes.

The resolver materializes deferred steps only after the
launch is confirmed or --batch was given.

## 7. Gradle project mapping

Obtain the project graph from Gradle itself.

The graph should include:

- Gradle project path
- Project directory
- Project name
- Available JVM source sets

Use verified IntelliJ module metadata when available.

Support conventional root and subproject source-set naming
only when mapping is unambiguous. Require test for JUnit and
main for Application and Spring Boot.

Do not blindly strip .main or split dotted names.

When several mappings are possible, require an explicit
--module override and show the candidates.

Composite builds and unusual module mappings may be
rejected in the proof of concept.

## 8. Gradle runtime resolver

Recommended implementation:

1. Generate a temporary Gradle init script.
2. Register narrowly scoped probe tasks.
3. Query the actual Gradle project graph.
4. Resolve the requested project and main source set.
5. If required, build the source-set outputs and runtime
   project dependencies.
6. Obtain sourceSets.main.runtimeClasspath.
7. Obtain the configured Java toolchain launcher.
8. Return structured JSON through a dedicated output file.
9. Validate and consume the result in Go.
10. Remove temporary files.

Use a unique temporary directory and task namespace.

Do not interpolate untrusted strings into Groovy code.
Pass parameters through structured data or validated
properties.

Do not parse ordinary Gradle console output as a
machine-readable protocol.

The probe must preserve classpath order.

For JUnit use test.runtimeClasspath, testClasses and its runtime
producers. Pass the configured selector as argv to a temporary
embedded Java source launcher using the project's JUnit Platform
Launcher API. Keep application and test settings in the same JVM
model and run the selected Java executable directly.

Ensure build dependencies for project dependency
artifacts are actually executed; merely requesting
runtimeClasspath.files is not sufficient.

Use Gradle's JavaToolchainService or other documented
launcher API where applicable.

Test against explicitly selected Gradle versions.
Do not promise compatibility with every Gradle release.

An alternative generated JavaExec task is acceptable
if it better preserves semantics, but document any
effect on process exit status, stdin and signals.

Prefer a resolved classpath followed by direct JVM
execution for the initial experiment.

## 9. Concrete process representation

    type ProcessSpec struct {
        Executable string
        Args       []string
        Dir        string
        Env        []string
    }

The actual Java invocation is conceptually:

    java [vmArgs] -cp [runtimeClasspath] [mainClass]
         [programArgs]

Use filepath.ListSeparator to join classpath entries.

Never add shell quoting to individual argv elements.

Reject classpath entries that cannot be represented
faithfully on the current platform.

Handle long command lines explicitly. Java argument
files can be evaluated as a later compatibility feature.
Do not silently truncate command lines.

## 10. Process execution

Use os/exec for native executables.

Resolve executable paths explicitly.

Inherit standard streams for foreground applications.

Implement cancellation and signal handling with
platform-specific code where necessary. On Unix, stop the
child on SIGTERM and SIGHUP as on an interrupt, but leave
SIGHUP ignored if runs was started that way, as by nohup. Do
not handle the closing of a Windows console, which ends the
child too.

Document process-tree termination limitations.

On Windows, .bat and .cmd wrappers require a dedicated
command-interpreter adapter. This is an exception to
the native argv rule.

Do not use a generic concatenated shell command.

Implement and test safe Windows wrapper argument
handling. Reject arguments that cannot be passed safely.

Do not claim full Windows support until actual
Windows integration tests pass.

## 11. Confirmation

A launch proceeds after the user confirms the launch
summary on the terminal, or immediately with --batch.
Each confirmation covers one invocation. Nothing is
remembered, which avoids repository identity, changed
scripts and revocation.

Decide the session mode from the command line only. Check
for terminals before printing the summary, so a launch
that cannot be confirmed fails without side effects.
Read the answer as one key in raw mode through the same
platform adapters as the picker, so no child input is
buffered. Restore the terminal before starting a process.

Passive operations remain passive in every mode.

Test that a repository containing a malicious wrapper
cannot cause execution during list, show or doctor, after
a declined confirmation or without a terminal and --batch.

## 12. Diagnostics

    type Diagnostic struct {
        Code     string
        Severity string
        Message  string
        Source   string
        Field    string
        Hint     string
    }

Suggested codes:

    E_CONFIG_NOT_FOUND
    E_INDEX_OUT_OF_RANGE
    E_AMBIGUOUS_NAME
    E_INVALID_XML
    E_UNSUPPORTED_TYPE
    E_UNSUPPORTED_FIELD
    E_UNSUPPORTED_BEFORE_STEP
    E_UNKNOWN_MACRO
    E_INVALID_ARGUMENTS
    E_MODULE_AMBIGUOUS
    E_MODULE_NOT_FOUND
    E_JDK_UNRESOLVED
    E_TOOL_NOT_FOUND
    E_WRAPPER_UNUSABLE
    E_CONFIRMATION_REQUIRED
    E_GRADLE_PROBE_FAILED
    E_CLASSPATH_UNRESOLVED
    E_PROCESS_START_FAILED
    E_COMMAND_TOO_LONG

An adapter marks a diagnostic ignorable when it skipped the
setting and the remaining RunSpec still describes a complete
launch. The planner alone decides, from the invocation's
--ignore-unsupported flag, whether to downgrade such
diagnostics to warnings. Adapters never consult the flag.

Diagnostics must include actionable context without
leaking environment values or credentials.

## 13. Testing architecture

Use table-driven unit tests for:

- XML parsing
- Argument tokenization
- Macro resolution
- Root selection
- Stable IDs
- Name ambiguity
- Environment merging
- Wrapper selection
- Module mapping
- Planning
- JSON serialization
- Redaction
- Confirmation and batch gating

Use fake process runners for resolver unit tests.

Use real Gradle and Maven fixtures for integration tests.

A fake resolver cannot establish actual JVM launch
compatibility.

## 14. Distribution

Produce one Go executable per OS and architecture.

Initial targets:

- linux/amd64
- linux/arm64
- darwin/amd64
- darwin/arm64
- windows/amd64

Prefer CGO_ENABLED=0 if dependencies permit.

No IDE runtime should be required.

Java, Gradle and Maven remain external project tools.

Cross-compilation verifies buildability, not runtime
compatibility.

## 15. Neovim plugin

    plugin/runs.lua        defines :Runs, loads nothing else
    lua/runs/init.lua      menu, terminal, completion
    lua/runs/health.lua    :checkhealth runs
    doc/runs.txt           :help runs

These directories sit at the repository root because plugin
managers add the root of a repository to 'runtimepath'. The
plugin can then also find an executable built in its own
checkout.

The plugin depends on `list --json`, `doctor --json`, the flags
that take a value and the internal `__complete` command that
the shell completion scripts use. It parses no human-readable
output of the CLI. Everything a launch prints or asks stays in
the terminal buffer, which gives the CLI a real terminal.

For debug it watches the output for the line in which the JVM
itself reports its JDWP port, then calls nvim-dap. Connecting to
the port to test it would use up the connection that the JVM
waits for. The line counts only while the CLI has a child
process. This relies on the CLI creating none before the
confirmation.
