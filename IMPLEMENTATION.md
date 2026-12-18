# runs: Implementation plan

## Milestone 1A: Passive discovery

Tasks:

1. Initialize the Go module.
2. Create the CLI entry point and help.
3. Implement project-root discovery.
4. Define normalized model and diagnostics.
5. Discover IntelliJ shared XML files.
6. Parse Application configurations.
7. Recognize unsupported configuration types.
8. Implement stable IDs and exact name lookup.
9. Implement list and show, including JSON.
10. Add malformed XML and duplicate-name fixtures.

Exit criteria:

    go test ./...
    go vet ./...
    runs list --json
    runs show Example --json

No external process execution is permitted.

## Milestone 1B: Static execution planning

Tasks:

1. Implement conservative argument tokenization.
2. Implement supported static macros.
3. Normalize environment and working directory.
4. Parse supported before-launch operations.
5. Identify unsupported execution-relevant fields.
6. Detect Gradle and Maven wrappers passively.
7. Implement plan and plan --json.
8. Implement invocation-scoped trust enforcement.

Exit criteria:

- Plans accurately represent deferred resolution.
- Unknown macros block execution.
- Unsupported before-launch operations block execution.
- Environment values are redacted.
- Passive commands do not execute wrapper scripts.

## Milestone 1C: First end-to-end Java application

This is the highest-priority technical experiment.

Tasks:

1. Create a minimal real Gradle Java fixture.
2. Include a shared IntelliJ Application configuration.
3. Implement wrapper invocation.
4. Implement the Gradle project graph probe.
5. Implement unambiguous module mapping.
6. Implement runtime classpath and launcher resolution.
7. Execute required build dependencies.
8. Implement native JVM process execution.
9. Preserve arguments, cwd and environment.
10. Propagate child exit codes.

Exit criteria:

    runs list
    runs show Example
    runs plan Example --json
    runs run Example --trust

The application must report the expected JVM property,
program arguments, environment and working directory.

A successful launch without IntelliJ is mandatory.

## Milestone 1D: Kotlin and multi-module validation

Tasks:

1. Create a real Kotlin JVM fixture.
2. Launch its configured generated main class.
3. Create a Gradle multi-project fixture.
4. Include runtime dependencies between projects.
5. Include resources and an external dependency.
6. Verify classpath order and artifact availability.
7. Test a configured Gradle Java toolchain.
8. Test ambiguous module mapping and --module.

Exit criteria:

- Java and Kotlin launch successfully.
- Multi-project dependencies resolve correctly.
- Resources are accessible at runtime.
- Required JDK selection is honored.
- Ambiguous mappings fail with actionable diagnostics.

## Milestone 1E: IntelliJ Spring Boot configurations

Support shared Spring Boot configurations through the
Gradle-backed JVM launch path described in
[SPEC.md, section 8.1](SPEC.md#81-spring-boot-configuration).

1. Capture representative IntelliJ Spring Boot XML fixtures
   with and without active profiles and property overrides.
2. Recognize `SpringBootApplicationConfigurationType` as
   `spring_boot`. Preserve `SPRING_BOOT_MAIN_CLASS` and the
   shared Application settings through list, show, plan and run.
3. Translate profiles and property overrides to JVM arguments.
   Test ordering, empty values, conflicts and redaction in
   human-readable and JSON output.
4. Verify IntelliJ defaults for provided dependencies. Accept
   but do not translate the IDE-only JMX and launch optimization
   settings. Block unsupported semantics with
   actionable diagnostics before launching the application.
5. Launch a real Gradle Spring Boot fixture with --trust.
   Verify the active profiles and effective properties through
   Spring's Environment, including a profile-specific resource.
   Keep network-dependent tests opt-in.

The milestone is complete when the fixture starts without
IntelliJ, observes the expected settings and exits with the
expected status. Passive commands, untrusted runs and runs
with static blockers must leave the recording wrapper untouched.

## Milestone 1F: Build-tool configurations

Tasks:

1. Parse IntelliJ Gradle configurations.
2. Preserve supported tasks and options.
3. Parse IntelliJ Maven configurations.
4. Preserve supported goals and profiles.
5. Implement wrapper-first invocation.
6. Reject unsupported fields.
7. Test real wrapper-backed executions.

Maven-backed Application and Spring Boot classpath
resolution remain deferred.

## Milestone 1G: Portability and release

Tasks:

1. Implement doctor and doctor --json.
2. Verify Linux and macOS execution.
3. Implement Windows wrapper invocation.
4. Test Windows paths and environment semantics.
5. Test spaces and non-ASCII paths.
6. Test process interruption.
7. Test long classpaths and command-line limits.
8. Add CI unit and integration test jobs.
9. Cross-compile release binaries.
10. Write README and compatibility documentation.

## Milestone 1H: CLI usability

Implement the [selector and terminal contract](SPEC.md#selectors)
before expanding to other adapters.

1. Assign consecutive list numbers starting at zero. Keep full
   IDs and exact names. Expose indices in human and JSON output.
2. Provide command-specific help, examples, actionable argument
   errors, readable tables, empty-state guidance and blocker details.
3. Offer terminal selection and filtering for bare runs, show and
   run. Keep explicit invocations and automation prompt-free.
4. Require the command-line trust flag for every launch. Give
   untrusted users the selected configuration and retry syntax.
5. Generate Bash and Zsh completion for commands, valid options,
   numbers, names and IDs. Respect --root and handle shell syntax
   safely without executing repository code.
6. Test real shells, terminal selection, redirected streams, trust,
   zero and overflow, duplicate and numeric names, ordering across
   files and a real Gradle launch by number.

## Milestone 1I: Keyboard navigation

Use an alternate screen with a highlighted cursor, keyboard
actions, scrolling, filtering and resize handling. Dumb terminals
require an explicit selector. Verify real key input, screen
restoration, resizing, trust, cancellation and child stdin handoff.

## Milestone 1J: Private configurations

Implement [workspace discovery](#private-intellij-idea-run-configurations)
and verify privacy by default and opt-in launches.

## Milestone 1K: JUnit

Implement [JUnit class and method selection](#intellij-idea-junit-run-configurations)
using the project's Gradle test runtime and JUnit Platform.

## Milestone 1L: JVM debugging

Add a Debug action and command for the final JVM. Verify a real
local JDWP attach and resume, non-suspended execution, port and
conflict validation, trust, and a passive debug plan. Document
external editor and terminal attachment.

## Milestone 1M: Ignoring unsupported settings

Mark diagnostics for settings that can be dropped without
leaving an incomplete launch. Add the opt-in
`--ignore-unsupported` flag to plan, run, debug and the picker,
report each dropped setting, and show ignorable entries in list
and the picker. Pass JVM options through unless they replace
the launch. Add a picker toggle that shows runnable entries
only. Verify real launches with dropped settings, including
Spring Boot with compile-only dependencies.

## Milestone 1N: Confirmation and batch sessions

Replace `--trust` and the plan command with the
[interactive and batch sessions](SPEC.md#interactive-and-batch-sessions)
of the specification. Where earlier milestones mention trust or
plan, this milestone takes precedence.

1. Remove `--trust`, exit code 6 and the retry hint. Add `--batch`
   and `--quiet` to every command.
2. Render the static plan as a launch summary on stderr. Use the
   same renderer for show. List each process in order with its
   executable, directory and environment changes, the full
   argument array of a build command or the final JVM, pending
   values, the debug endpoint and dropped settings. Fold the
   wrapper and Make-default notices into the summary.
3. Interactively, check for terminal stdin and stderr, print the
   summary and read one key. Start nothing on any answer other
   than Enter or y. Without a terminal or --batch, exit 2
   before printing the summary.
4. In batch sessions start without prompting. Suppress the
   summary and notices with --quiet but keep warnings and errors.
5. Remove the plan command and `plan --debug`. Add the `launch`
   object to `show --json`. Drop Plan from the picker and send
   its Run and Debug choices through the same confirmation.
6. Update help, completion, README and all tests. Verify with real
   keystrokes that Enter launches, n and Ctrl-C start nothing, the
   child still receives stdin, redirected streams without --batch
   start nothing and --batch --quiet prints only child output.

## Milestone 1O: Picker toggles

Toggle `--workspace` and `--ignore-unsupported` with keys in the
picker and show the state of each toggle, also on narrow
terminals. Verify with real keystrokes that the private file is
read only after the toggle, that a changed root and shifted
numbers reach the launch, and that its summary lists the dropped
settings.

## Milestone 1P: Readable output

Style and lay out [human-readable output](SPEC.md#human-readable-output)
on a terminal. Keep redirected output plain and JSON unchanged.
Verify in a real terminal that each stream decides for itself, that
NO_COLOR and dumb terminals get no escape sequences, and that narrow
terminals wrap commands between arguments.

## Milestone 1Q: Neovim plugin

Add the [Neovim plugin](SPEC.md#51-neovim-plugin) at the repository
root, where plugin managers expect it. Drive a second Neovim with
real keystrokes against the real CLI. Verify that the menu, the
CLI's question, declining, repeating, restarting and stopping work,
that arguments arrive unchanged and that closing the terminal or
Neovim leaves no JVM behind. Verify that debug attaches nvim-dap
once the JVM listens, and only then.

## Required test matrix

| Scenario | Expected result |
|---|---|
| Java single project | Launch succeeds |
| Kotlin JVM project | Launch succeeds |
| Gradle multi-project | Dependencies available |
| IntelliJ Spring Boot configuration | Configured main class starts a real Spring application |
| Multiple active profiles | Spring observes the requested order and profile-specific properties |
| No profiles selected | No generated profile override |
| Spring property overrides | Effective values match and sensitive values stay redacted in CLI output |
| Unsupported Spring Boot setting or ambiguous precedence | Actionable diagnostic blocks launch |
| Resources | Available on runtime classpath |
| JVM options | Properties reach application |
| Quoted arguments | Boundaries preserved |
| Empty argument | Preserved |
| Additional CLI args | Appended |
| Environment overrides | Applied |
| Working directory | Correct |
| Paths with spaces | Correct |
| Duplicate names | Ambiguity diagnostic |
| Unknown macro | Execution blocked |
| Unsupported before step | Execution blocked |
| Explicitly disabled build | No unintended build |
| Missing JDK | Actionable diagnostic |
| Missing wrapper executable | Actionable diagnostic |
| Declined confirmation | No execution, exit 1 |
| No terminal and no --batch | No execution, exit 2 |
| --batch | Summary on stderr, no prompt |
| --batch --quiet | No summary, warnings and errors kept |
| Malicious wrapper in passive command | No execution |
| Child exits 42 | runs exits 42 |
| Invalid XML | Structured diagnostic |
| Windows wrapper arguments | Safely preserved or rejected |
| List positions | Contiguous from zero, unchanged by menu filters |
| Numeric names and duplicate names | Reachable by full ID |
| Help, JSON, pipes and shell completion | No picker, prompt or project execution |
| Terminal cancellation | No launch or persistent state |

## Milestone 2: VS Code interoperability

Do not start until Milestone 1 is evaluated.

Potential scope:

- JSONC launch.json parsing.
- Java launch configurations.
- Static variable substitution.
- Supported preLaunchTask operations.
- Integration with the existing normalized model.

Dynamic extension commands and debugger-specific
semantics remain unsupported unless explicitly designed.

## Later milestones

- Eclipse Java .launch adapter.
- Maven-backed Application and Spring Boot classpath resolution.
- DAP integration.
- Persistent trust management.
- Integrations for editors other than Neovim.
- Export to existing task runners.

## IntelliJ milestone details

### Private IntelliJ IDEA run configurations

Support project-local configurations that developers keep in
[`.idea/workspace.xml`](https://www.jetbrains.com/help/idea/run-debug-configuration-java-application.html)
without sharing them. Require `--workspace` to include them.

1. Add explicit opt-in discovery of the workspace's `RunManager`
   configurations. Ignore unrelated workspace components. Distinguish
   saved configurations, temporary entries and templates using fixtures.
2. Show the private source in list, show, plan and JSON. Give each
   entry a stable ID and report name collisions with shared entries.
3. Reuse the supported launch adapters and invocation-scoped trust.
   Diagnose unresolved template settings before executing anything.
4. Test with sanitized workspace files. Verify default discovery
   leaves private files unread, opt-in inspection stays passive,
   secrets stay redacted and launch leaves the workspace unchanged.

### IntelliJ IDEA JUnit run configurations

Support [IntelliJ JUnit configurations](https://www.jetbrains.com/help/idea/run-debug-configuration-junit.html)
from shared XML and, with the private source enabled, workspace XML.
The initial supported subset is defined in SPEC.md section 8.2.

1. Recognize `JUnit` and expose the test selector, module and launch
   settings in list, show, plan and JSON. Start with class and method
   selectors. Cover package, pattern and other selectors as their
   behavior is verified.
2. Resolve the project's test runtime through its build tool after
   `--trust`. Preserve the test scope, JDK, JVM options, environment,
   working directory and before-launch behavior.
3. Block unsupported or ambiguous selectors and runner options with
   actionable diagnostics. Never widen a selection to the whole suite.
4. Use real passing and failing tests plus an unrelated test to verify
   exactly which tests ran. Check no-match diagnostics, exit status,
   redaction and passive inspection without IntelliJ.

### Interactive debugging

The picker launches a JVM listening for a local debugger. Editor
adapters remain external. Preserve the same trust, cancellation
and automation rules.

## Product validation

The proof of concept is not successful merely because
it launches a synthetic Hello World project.

After the initial implementation:

1. Collect 30-50 real shared IntelliJ configurations
   from diverse public repositories, including Spring Boot
   configurations.
2. Classify them by type and execution semantics.
3. Measure static discovery coverage.
4. Measure supported configuration coverage.
5. Measure successful execution among supported cases.
6. Record every blocking reason.
7. Compare with equivalent hand-written shell commands.
8. Evaluate whether developers repeatedly use runs
   rather than migrate configurations once.

Keep the corpus reproducible and respect repository
licenses. Do not execute untrusted repositories without
review and explicit authorization.

A first measurement of 40 shared configurations from 40
public repositories, with its scanner, is preserved in
commit 9f56b43 under `validation/` and `tools/corpus/`.
Both were removed from the tree afterwards.

## Go/no-go criteria

Continue if the tool can faithfully execute a useful
subset of real repository configurations without
requiring repository-specific patches.

Reconsider the product if most configurations require
IDE-specific project state, custom plugins or substantial
manual overrides.

The coverage thresholds are intentionally not fixed
until an initial representative corpus is measured.
