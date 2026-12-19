# runs: Product specification

Status: Proof of concept
Language: Go
Interface: Command-line executable

## 1. Problem

Java and Kotlin repositories often contain named run
configurations that encode application launch intent:

- Main class
- Module and runtime classpath
- JVM options
- Program arguments
- Environment variables
- Working directory
- JDK selection
- Before-launch operations

These configurations are typically consumed by IDEs.
Terminal users, lightweight editors and coding agents
must reconstruct equivalent commands manually.

runs should reuse that existing intent.

## 2. Product goals

- Discover existing named run configurations.
- Explain what each configuration does.
- Show exactly what a launch will execute before it starts.
- Execute supported configurations without an IDE.
- Provide deterministic machine-readable interfaces.
- Explicitly identify unsupported configurations.
- Preserve execution semantics within the supported subset.

The CLI should complement, not replace, build tools.

## 3. Target users

- Java and Kotlin developers using Vim or Neovim.
- Developers working primarily in terminals.
- Coding agents such as Codex CLI.
- Teams sharing IntelliJ configurations through Git.
- Developers operating on remote development machines.

## 4. CLI contract

    runs
    runs list [--json]
    runs show <selector> [--json]
    runs run <selector> [-- arg1 arg2]
    runs debug <selector> [--port <number>] [--no-suspend]
    runs doctor [--json]
    runs completion bash|zsh
    runs help [command]
    runs <command> --help
    runs --version

Common options where applicable:

    --root <directory>
    --workspace
    --json
    --batch
    --quiet
    --java-home <directory>
    --module <gradle-project-path>
    --ignore-unsupported

An explicit --root overrides automatic root discovery.

--module is an invocation-level override for Application,
Spring Boot and JUnit configurations. It is not persisted to
the repository.

Arguments after -- append to configured program arguments
for Application and Spring Boot configurations. Reject
trailing arguments for JUnit and build-tool configurations.

### Selectors

Accept a list number, full textual ID or exact case-sensitive
name in show, run and debug. Use the same ordered inventory
in these commands, list, doctor, menus and shell completion.

- Number configurations consecutively from 0 across all files.
  Sort by slash-normalized relative file path, then document
  order. Include unsupported and invalid entries. A file-level
  diagnostic without a configuration consumes no number.
- A nonempty string of ASCII digits always selects a decimal
  position, including leading zeros. Out-of-range positions,
  including overflow, fail with exit 3 and a useful range or
  empty-list message. Never fall back to a name.
- Full IDs take priority over display names. Use a full ID
  for a numeric name or to disambiguate duplicate names.
  Keep the existing per-file suffix on each textual ID.
- Positions can change after additions, deletions, edits or a
  change of root. Do not persist a number mapping. Recommend
  full IDs for automation. Filtering never renumbers entries.
  Including the workspace can change positions. Pass the same
  --root and --workspace to every command that uses a number.

For example, `runs show 0` inspects the first entry and
`runs run 0` launches it.

### Interactive and batch sessions

run and debug behave like an IDE's Run and Debug buttons.
The user selects a configuration, sees what will execute,
starts it and watches its output.

A session is interactive unless `--batch` is given. Never
infer batch mode from redirected streams or environment
variables.

Before run or debug starts any process, including a
repository wrapper or a Gradle query, print a launch
summary on stderr:

- The list number, name and full ID of the configuration.
- In order, each process runs will start, with its
  executable, working directory and environment changes.
- The complete argument array of the configured build
  command or the final JVM. For a Gradle query that
  prepares a JVM launch, the executable, directory and what
  it builds and resolves suffice.
- Values a build tool determines during the launch, such
  as the Gradle-selected Java or the runtime classpath,
  marked as pending instead of guessed.
- The debug endpoint with an example attach command.
- Every setting dropped by --ignore-unsupported.

Quote arguments for display only. Redact secrets and
environment values as described in section 8. If static
diagnostics block the launch, report them and exit before
printing a summary or prompting.

In an interactive session, ask on stderr whether to
continue after the summary and read a single key from the
terminal. Enter, y and Y continue. Any other key, including
n, Escape, Ctrl-C and unknown key sequences, and end of
input cancel, start nothing and exit 1. If the summary or
question cannot be written, start nothing. Discard keys
typed before the question appears: they do not answer it.
Read nothing beyond the answer, so the child receives all
later input.
stdin and stderr must be terminals. Otherwise start
nothing, exit 2 and explain that --batch launches without
confirmation. A dumb terminal can answer the prompt even
though it cannot draw the picker.

In a batch session, never prompt and never open the picker.
Print the summary and start immediately. `--quiet`
suppresses the summary and other informational notices.
Warnings about dropped settings and all errors still go to
stderr. The summary is the question in an interactive
session, so --quiet does not hide it there.

Every command accepts --batch and --quiet. Outside run and
debug, --batch only disables the picker and --quiet has no
effect. Neither changes JSON output.

### Terminal interaction

In an interactive session where stdin, stdout and stderr are
terminals, `runs`, `runs show`, `runs run` and `runs debug`
without a selector offer a keyboard-driven picker. Bare `runs`
offers Show, Run and Debug. Support name filtering, display
number, kind, source and compatibility, and explain blocked
choices. Allow cancellation without side effects. Use a
full-screen, highlighted list on capable terminals. Up and
Down move the selection. Home, End and page keys navigate long
lists. Left, Right and Tab change action in the bare picker.
Enter confirms, / edits a live name filter, Escape backs out
and Ctrl-C cancels. Allow number jumps. A key toggles a view of
runnable entries only, those not blocked by static diagnostics
for the selected action under the current flags. Two more keys
toggle `--workspace` and `--ignore-unsupported`. Each starts as
given on the command line, has the same effect as the flag and
applies to the picker and the launch chosen in it. Never persist
it. Toggling `--workspace` detects the root and scans again, so
numbers and the root can change. Keep the selected entry when it
is still listed, and report an unreadable or empty workspace.
`runs show` has no toggle for `--ignore-unsupported`, which it
does not accept. Display shortcuts, the state of each toggle, the
selected source and blockers. Handle resizing. Dumb terminals and unavailable
console modes cannot draw the picker. Treat them like
redirected streams and require an explicit selector. Leaving
the picker without a choice exits 0.

Open the picker even if there are no shared configurations or no
root marker, because only the user can ask for private ones.
Explain the empty list. Leaving it while the list is empty
reports that no configuration was found and exits 3.

Keep prompts on stderr and preserve child stdin and stdout.
Restore terminal modes, screen and cursor on exit, including
cancellation and before invoking any build or child process.
Choosing Run or Debug in the picker leads to the same launch
summary and confirmation as an explicit selector.

--batch, explicit selectors, JSON, help, shell completion,
other commands and redirected streams bypass the picker.
Missing required arguments produce exit 2 with
command-specific usage, examples and quoting guidance. `-h`
and `--help` work without a project. No arguments after the
program-argument delimiter are interpreted as CLI flags.

### Human-readable output

Style and wrap text for a person at a terminal. Decide for
stdout and stderr separately. A stream that is not a terminal
gets plain text without escape sequences or wrapping. A
non-empty NO_COLOR, TERM=dumb and a console without virtual
terminal support turn colors off. The picker then still
highlights the selection.

Color never carries meaning alone: the text states every
status, warning and error. Use the terminal's own palette.
Break long commands in launch steps between arguments only and
mark each broken line as continued. Print the attach command and
help examples on one line for copying. If a table is wider than the terminal, move
the full ID and details below the name instead of dropping a
column.

Escape control characters in repository data before styling.
Give child processes the original streams and an unchanged
console mode. JSON, completion and child output are never
styled. The human layout is not a stable interface.

## 5. Command semantics

### list

Discover configurations and show:

- Stable identifier
- Zero-based list number
- Display name
- Source format and file
- Configuration kind
- Support status
- Blocking diagnostics, if any

Sort deterministically. Use labelled columns for humans,
show actionable blockers and explain an empty list.

Discovery must not invoke Gradle, Maven, Java, shell
scripts, tool managers or repository-defined programs.

### show

Display the normalized configuration, its diagnostics and
the launch summary that run would print without launch
options. Do not execute repository code or resolve
dependencies dynamically.

Distinguish source values, defaults and unresolved values.
Do not pretend that a deferred classpath or JDK is already
resolved. State whether static diagnostics, including
missing local prerequisites such as the working directory or
build tool, block run.

### run

Select a configuration and print the launch summary. Wait
for confirmation in an interactive session or proceed in a
batch session. Only then execute repository code, including
build scripts and wrapper scripts. Resolve the deferred
steps, validate the resulting execution and execute it.

Inherit stdin, stdout and stderr.

Propagate the final child process exit code where
the platform permits.

Do not offer --json for run. Child output
must remain available without JSON framing.

### debug

Follow run's selector, argv, streams, exit status, summary and
confirmation rules. Add JDWP only to the final target JVM of
Application, Spring Boot or JUnit. Reject build invocations and
conflicting JDWP settings. Use a loopback listener at 127.0.0.1,
port 5005 by default or an explicit decimal --port from 1 to
65535. Suspend until attachment unless --no-suspend was supplied.
Show the JDWP option and the endpoint in the launch summary.
Never install or start an editor, adapter, or debugger client.

### Ignoring unsupported settings

By default unsupported settings block run and debug.
`--ignore-unsupported` on these commands and the picker drops
settings whose diagnostics are marked ignorable and launches the
rest. A setting is ignorable only when the remaining
configuration still describes a complete launch, for example an
unknown option, element or attribute, an extra before-launch
step, an inherited workspace template or IntelliJ's provided
scope. Unknown types, invalid fields, unknown macros, JUnit
selectors other than class and method, and JVM options that
replace the launch remain blocking. List each dropped setting
in the launch summary. Report a setting that is dropped only
during resolution, such as compile-only dependencies, as a
warning when it is found. Never apply the flag implicitly. Its
toggle in the picker is an explicit choice for one launch.
Show ignorable entries as such in list, show and the picker.

### doctor

Report root discovery, platform, Java candidates,
wrapper availability, installed tool candidates and
configuration compatibility.

Default doctor is passive. Do not execute repository
programs or install missing tools.

### completion

Print a script for Bash or Zsh. Installation is manual.
Complete commands, applicable options, numbers, unique names
and full IDs using passive discovery with the specified root.
Avoid ambiguous name suggestions. Preserve spaces and shell
metacharacters as data. Never evaluate repository content as
shell source. Stop completion after `--`. Completion and help
must work without Gradle, Maven or Java and never run project
code.

## 5.1. Neovim plugin

The repository root is also a plugin for Neovim 0.11 or newer.
It is a front end only. The CLI alone discovers, explains,
confirms and launches. Use Neovim's own interfaces instead of
a custom UI.

- Provide one command, `:Runs`, with the subcommands `run`,
  `debug`, `show`, `last` and `stop`. `run`, `debug` and `show`
  take the CLI's arguments and pass them on as an array without
  a shell. Complete them with the CLI's completion candidates.
  Neovim commands cannot carry an empty argument.
- Without a selector, offer the entries of `runs list --json`
  through `vim.ui.select`, scanned with the given `--root` and
  `--workspace`, and pass the full ID of the choice. Show
  blocked entries as such. Leave build-tool entries out for
  debug.
- Start the CLI in a terminal buffer, so that the launch
  summary and confirmation of section 5 apply unchanged. Never
  add `--batch`, `--workspace` or `--ignore-unsupported`.
- `last` repeats the latest run or debug command of the session
  with the same arguments. The CLI asks again unless they
  include `--batch`. While the launch is still running, refuse
  without `!` and stop it first with `!`. `stop` interrupts it
  like Ctrl-C. `show` and help leave this launch alone.
- Respect command modifiers for the window and 'autowrite'.
  `run`, `debug` and `last` write before scanning, because a
  buffer can hold a configuration. `show` writes nothing.
- Work without a setup call, define no mappings and load no
  module before first use. `vim.g.runs` can set the executable
  and the window, nothing that changes what is launched.
- Never resolve the executable relative to the current
  directory or drive. Skip relative PATH entries and reject a
  relative configured path.
- Provide `:help runs` and a passive `:checkhealth runs`.

The CLI never starts a debugger client. The plugin may hand a
debug launch to one the user already has: when a whole line of
output after the confirmation reports that a JVM listens on the
chosen port, attach nvim-dap once through its `java` adapter.
Attach only while the CLI has a child process. It has none
before the confirmation, so nothing typed or printed by then can
cause an earlier attachment. Text that the launch summary quotes
never counts. Do so for debug only. Never install or configure
nvim-dap or an adapter, and never load it through a relative
entry of Lua's module path. A relative 'runtimepath' entry is
the user's own choice: Neovim itself already runs plugins from
it. Without nvim-dap leave the JVM waiting. Without the adapter,
if the project root cannot be determined again or if nvim-dap
would expand `${` in its path, also say why nothing was attached.

## 6. Repository discovery

Search upward from the current directory for a project
root containing one or more recognized markers:

- .run/
- .idea/runConfigurations/
- .idea/workspace.xml (only with --workspace or its picker
  toggle)
- settings.gradle
- settings.gradle.kts
- build.gradle
- build.gradle.kts
- pom.xml
- .git

Document root-selection precedence.

Prefer an explicit --root when multiple nested projects
make automatic selection ambiguous.

Do not recursively scan arbitrary directories.

Do not follow configuration symlinks outside the root.

## 7. Source formats

IntelliJ shared run configurations:

    .run/*.run.xml
    .idea/runConfigurations/*.xml

Supported configuration kinds:

1. Application, backed by a conventional Gradle JVM
   main source set.
2. Spring Boot, backed by a conventional Gradle JVM
   main source set.
3. Gradle, containing explicitly configured tasks.
4. Maven, containing explicitly configured goals.
5. JUnit, using a Gradle JVM test source set.

### Private IntelliJ configurations

Only `--workspace` or its toggle in the picker includes the
project's `.idea/workspace.xml` alongside the shared files,
including in menus and completion. Without that choice do not
probe or read this file. Never write it.
Apply the XML size and symlink limits to private input. Only
read direct configurations of the project's RunManager component.
Ignore unrelated components and recent-history references.
Skip templates. Distinguish saved and temporary entries via
`workspace` in list, show and launch summaries. Preserve the document
ordinal among RunManager configuration elements in the ID,
including slots occupied by templates. Name collisions follow
the ordinary ambiguity rules. Block unresolved inheritance of
template tasks. Never expose unrelated workspace state.

Unknown configuration types must remain discoverable
but be marked unsupported.

## 8. Application configuration

Illustrative IntelliJ XML:

    <component name="ProjectRunConfigurationManager">
      <configuration name="Example" type="Application"
                     factoryName="Application">
        <option name="MAIN_CLASS_NAME"
                value="example.Main"/>
        <module name="example.main"/>
        <option name="VM_PARAMETERS"
                value="-Xmx512m -Dmode=dev"/>
        <option name="PROGRAM_PARAMETERS"
                value='--message "hello world"'/>
        <option name="WORKING_DIRECTORY"
                value="$PROJECT_DIR$"/>
        <envs>
          <env name="APP_ENV" value="development"/>
        </envs>
        <method v="2">
          <option name="Make" enabled="true"/>
        </method>
      </configuration>
    </component>

This is an illustrative fixture, not a complete or
official IntelliJ XML schema.

Support:

- Explicit main class, including Kotlin-generated classes.
- Conventional Gradle main source sets.
- JVM argument arrays.
- Program argument arrays.
- Environment overrides and inheritance.
- Working directory.
- Supported JDK selection.
- Standard build-before-launch behavior.

Do not infer a Kotlin main class from a filename.
Use the main class recorded in the configuration.

### Arguments

Implement a documented conservative IntelliJ-compatible
argument tokenizer.

Preserve quoted spaces and empty quoted arguments.
Test backslashes, Windows paths and malformed quoting.

Do not apply shell expansion, globbing, command
substitution or environment interpolation implicitly.

If syntax cannot be interpreted reliably, reject it.

Pass JVM options to java unchanged, except options that replace
the planned classpath, main class or launch mode: classpath,
jar, module and module-path options, source-file mode, version
and help modes, argument files and bare words. Accept a
separate value only after --add-opens, --add-exports,
--add-reads, --add-modules, --enable-native-access and
--limit-modules.

### Macros

Initially support only verified static macros, including:

    $PROJECT_DIR$
    $USER_HOME$

Support additional macros only with fixtures establishing
their actual source-format semantics.

Expand macros within already parsed argument tokens
where appropriate, preserving argument boundaries.

Unknown macros and unresolved required values block run.

### Environment

Inherit the current environment unless the configuration
explicitly disables inheritance.

Overlay configured variables.

Respect Windows case-insensitive environment names.

Redact environment values in show, launch summaries and
diagnostics.
Do not persist secrets.

### Working directory

Resolve supported macros and relative paths.

Use the documented source-format default when known.
If a required default cannot be established, diagnose it.

Validate existence before launching.

### Before-launch operations

Recognize standard enabled Make/build operations.

Translate them into the appropriate Gradle build
dependencies for the selected main source set.

Reject enabled external tools, compound configurations,
unknown tasks and unsupported before-launch operations.

Report each rejected operation as its own diagnostic, with
the field `method#N/Type`. N is the operation's position
in the before-launch list, counted from 0, and Type is its
IntelliJ task type, such as `RunConfigurationTask`. Omit
Type when it is not a plain identifier. Never print the
operation's other attributes, which can carry values.

Disabled operations must not execute.

Do not silently ignore the distinction between an
explicitly disabled build and a required build.

## 8.1. Spring Boot configuration

Recognize shared IntelliJ configurations whose type is
`SpringBootApplicationConfigurationType`. Report the kind
`spring_boot` in discovery and JSON. An Application
configuration that starts Spring Boot keeps its original
kind and settings.

Use the explicit `SPRING_BOOT_MAIN_CLASS`. Apply section 8
to the shared module, JVM options, program arguments,
environment, working directory, JDK and before-launch
settings. Resolve the runtime through Gradle as described
in section 9 and launch the JVM directly. Do not infer a
main class or substitute a `bootRun` task.

Follow the [IntelliJ Spring Boot launch settings](https://www.jetbrains.com/help/idea/run-debug-configuration-spring-boot.html)
when translating Spring options into JVM arguments.

- Pass configured `ACTIVE_PROFILES` in order as one
  `-Dspring.profiles.active=...` JVM argument. When no
  profiles are selected, do not add this argument.
- Pass configuration property overrides as individual
  `-Dkey=value` JVM arguments. Keep explicitly configured
  program arguments and environment variables in their
  original channels so Spring can apply its precedence rules.
- Show the source of each generated JVM option in show and
  the launch summary. Redact sensitive values in all representations,
  including generated arguments and diagnostics.
- Validate but do not translate `ENABLE_JMX_AGENT` and
  `ENABLE_LAUNCH_OPTIMIZATION`. They serve IntelliJ's own
  tooling, the Actuator tab and faster IDE restarts. Their
  flags expose management endpoints, disable bytecode
  verification and warn on current JDKs.

Verify execution-relevant defaults such as provided-scope
dependencies against fixtures.
If a setting, default or conflicting override cannot be
reproduced faithfully, block execution with a diagnostic
that names the field and explains how to resolve it.

## 8.2. JUnit configuration

Recognize IntelliJ `JUnit` as `junit`. Support explicit
`TEST_OBJECT` class and method with a literal `MAIN_CLASS_NAME`
and, for a method, one unambiguous zero-argument `METHOD_NAME`.
Expose the selector and module in list, show and launch summaries, including
JSON. Reuse section 8 for JVM, JDK, directory, environment and
Make. Reject program arguments, conflicting or missing selectors,
patterns, packages, custom search scopes, repeats, forks, tags
and unknown runner settings. Never broaden test selection.
Program arguments and runner settings are ignorable. Selectors
are not, so ignoring never changes which tests run.

At launch, use Gradle's conventional test runtime, test outputs
and dependencies. Match the test module, including `.test`.
Use an exact JUnit Platform discovery request in the selected JVM
with the project's launcher and engine. Require a full JDK with
source-file launch support. Do not fetch a runner independently
or substitute a build's test task. Report missing prerequisites,
no matches and failures distinctly. Never retry a failed selector
as a broader one. Return nonzero on no matches or test failure.

## 9. Gradle-backed JVM execution

Gradle is the authority for:

- Project structure
- Source sets
- Compiled outputs
- Resources
- Runtime dependencies
- Project dependencies
- JVM toolchain selection

Use a temporary Gradle init script or another supported
Gradle API mechanism to obtain the runtime classpath
and Java launcher.

Do not parse Gradle build scripts as if they were
declarative dependency manifests.

Do not edit the user's build files.

Support conventional non-JPMS JVM
applications with a main source set and JUnit with a test source set.

Reject custom classpath modifications, unsupported
source sets and module-path launches.

## 10. Gradle and Maven run configurations

Preserve explicitly configured tasks or goals, project
directory, profiles, supported options and environment.

Use repository wrappers where available.

Do not convert Maven goals into Gradle tasks or vice versa.

Do not infer arbitrary task or goal defaults.

Unsupported IDE-specific fields block execution.

Maven-backed Application and Spring Boot classpath
resolution is deferred.
Maven goal configurations are in scope.

## 11. Tool resolution

Build tools:

1. Explicit supported executable override, if implemented.
2. Repository wrapper.
3. Installed executable on PATH.

Wrapper names:

    gradlew
    gradlew.bat
    mvnw
    mvnw.cmd

An existing but unusable wrapper must produce a
diagnostic rather than silently selecting another version.

For Application, Spring Boot and JUnit, select Java in this order.

1. Explicit --java-home.
2. Resolvable configuration-specific JDK selection.
3. Gradle-selected JVM toolchain.
4. Project tool-manager environment, when verifiable.
5. JAVA_HOME.
6. java on PATH.

Do not fall back silently when an explicit JDK
requirement cannot be satisfied.

Distinguish the JVM used to run Gradle from the JVM
used to launch the application.

Full mise, asdf and SDKMAN integrations are deferred.
Already activated environments may be used.

## 12. Security and confirmation

Repository wrappers and build scripts are executable code.

Even a Gradle classpath query can execute arbitrary
repository build logic.

Therefore:

- list, show, default doctor, help and completion are passive
  in every session.
- Only run and debug start processes: after the user confirms
  the launch summary, or immediately with --batch.
- Without --batch and without a terminal to confirm on,
  start nothing.
- Each confirmation covers one invocation. Do not remember
  confirmations or approved repositories.
- Do not bypass sandbox or OS permissions.
- Do not automatically execute .envrc or shell profiles.
- Do not claim that confirmation provides isolation.

## 13. Machine-readable interface

Use JSON schemaVersion 1.

Example list response:

    {
      "schemaVersion": 1,
      "configurations": [
        {
          "id": "intellij:.run/example.run.xml#0",
          "index": 0,
          "name": "Example",
          "kind": "application",
          "source": ".run/example.run.xml",
          "status": "needs_resolution",
          "diagnostics": []
        }
      ],
      "diagnostics": []
    }

Statuses:

- supported
- needs_resolution
- unsupported
- invalid

A configuration marked needs_resolution is not
guaranteed to be executable.

An unsupported configuration whose diagnostics all carry
`"ignorable": true` can run with --ignore-unsupported.

`show --json` returns the normalized configuration with a
`launch` object. It states whether run is blocked and lists
the steps run would perform without launch options. Its
`diagnostics` hold missing local prerequisites such as the
working directory or build tool. The top-level `diagnostics`
are the configuration diagnostics also shown by list.
show replaces the former plan command and its document.

Example show response, abridged:

    {
      "schemaVersion": 1,
      "id": "intellij:.run/example.run.xml#0",
      "index": 0,
      "name": "Example",
      "kind": "application",
      "source": ".run/example.run.xml",
      "status": "needs_resolution",
      "application": {
        "mainClass": "example.Main"
      },
      "launch": {
        "blocked": false,
        "steps": [
          {
            "kind": "resolve_gradle_project"
          },
          {
            "kind": "build_and_resolve_runtime"
          },
          {
            "kind": "launch_jvm",
            "mainClass": "example.Main",
            "vmArgs": ["-Xmx512m", "-Dmode=dev"],
            "programArgs": ["--message", "hello world"]
          }
        ],
        "diagnostics": []
      },
      "diagnostics": []
    }

JSON commands must emit one valid JSON document on
stdout, including structured errors.

Human-readable logs belong on stderr.

Identifiers must be deterministic and unambiguous.
Names may be used only when they identify exactly one
configuration.

The additive integer `index` in list, doctor and show is a
position in the current inventory. Always emit zero. Preserve schemaVersion 1 and
the existing textual IDs. JSON never contains menu output.

## 14. Exit codes

CLI-generated exit codes:

- 0: success
- 1: internal or general failure, or a launch cancelled
  at the confirmation prompt
- 2: invalid CLI usage, including run or debug without
  --batch and without a terminal for confirmation
- 3: configuration not found or ambiguous
- 4: unsupported or invalid configuration
- 5: required tool or resolution failure

Code 6, formerly trust required, is no longer used.

For a successfully launched child process, propagate
its exit status instead of remapping it.

Document that child exit codes can overlap CLI codes.

## 15. Acceptance criteria

Every release meets these criteria:

- Shared IntelliJ configurations are discovered.
- Duplicate names are handled without guessing.
- Numbers, names and IDs resolve consistently across commands.
- CLI help and diagnostics include usable examples.
- Interactive launches print the summary and start nothing
  until confirmed. Cancellation, and redirected stdin or
  stderr without --batch, start nothing. Batch launches start
  without a prompt and print the summary unless --quiet.
  Application streams are preserved in every case.
- Arrow navigation, highlighting, filtering, resizing and terminal
  restoration work with real keystrokes.
- Private saved and temporary entries require explicit opt-in.
- JUnit class and method launches run only the selected tests,
  with verified success, failure and no-match behavior.
- Bash and Zsh completion work without executing project code.
- The Neovim plugin picks, confirms, repeats and stops launches
  with real keystrokes. Closing the terminal buffer or Neovim
  leaves no launched application or test JVM behind.
- list, show and doctor produce valid deterministic JSON.
- Passive commands never execute repository code.
- A Java Gradle Application launches successfully.
- A Kotlin Gradle Application launches successfully.
- A real Gradle-backed Spring Boot application starts
  from shared IntelliJ Spring Boot XML without an IDE.
  Its Spring environment reports the expected active
  profiles and effective property values.
- Multi-module runtime dependencies resolve correctly.
- Resources are present on the runtime classpath.
- JVM arguments, program arguments, cwd and environment
  reach the launched process correctly.
- Gradle and Maven goal configurations use wrappers.
- Unsupported settings block execution unless they are ignorable
  and --ignore-unsupported was supplied.
- Child exit codes propagate.
- Paths containing spaces work.
- Tests cover malformed and ambiguous configurations.
- Linux, macOS and Windows behavior is documented and
  tested wherever runners are available.

### Required test matrix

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
| Help, JSON and shell completion | No picker, prompt or project execution |
| Redirected stdout | No picker, a launch still asks |
| Terminal cancellation | No launch or persistent state |

### Go/no-go criteria

Continue if the tool can faithfully execute a useful
subset of real repository configurations without
requiring repository-specific patches.

Reconsider the product if most configurations require
IDE-specific project state, custom plugins or substantial
manual overrides.

The coverage thresholds are intentionally not fixed
until a representative corpus is measured.

## 16. Explicitly deferred

Planned work is tracked in
[GitHub issues](https://github.com/aeisele/runs/issues).
Starting a deferred item begins with a change to this
specification.

- VS Code launch.json and tasks.json.
- Eclipse .launch files.
- Built-in DAP, debugger clients and remote listeners. The
  Neovim plugin only attaches an installed nvim-dap.
- LSP integration.
- JUnit selectors beyond section 8.2.
- Maven-backed Application and Spring Boot classpath resolution.
- Android and other plugin types outside section 7.
- JPMS and custom module paths.
- Remote execution and containers.
- Compound configurations.
- Arbitrary shell tasks.
- Remembered confirmations or approved repositories.
- A new configuration language.

## 17. Versions

Releases follow [Semantic Versioning 2.0.0](https://semver.org/spec/v2.0.0.html).
Each release is an annotated Git tag on master such as `v0.1.0`
or, for a pre-release, `v0.2.0-rc.1`. Do not use build metadata
such as `+build.1`, which Go does not accept in version tags.

The version covers the interfaces that scripts, editors and
configurations depend on:

- Commands, options and the way selectors resolve.
- Exit codes.
- The structure of the JSON output.
- Textual configuration IDs.
- The `:Runs` command and the fields of `vim.g.runs`.

Human-readable output, the wording of diagnostics and the
internal `__complete` command can change in any release.

Before 1.0.0, increase the minor version for new features and
incompatible changes, and the patch version for fixes. Name
incompatible changes in the release notes.

The JSON schemaVersion is independent of the release version.
Increase it only for incompatible changes to the JSON output.
Added fields keep it.

Every release archive contains the executable, the project's
license and the notices of all third-party code compiled into it.

Never move or reuse a published tag. The Go module proxy keeps
the first version it saw. Correct a faulty release with a new
patch version.
