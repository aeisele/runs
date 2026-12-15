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
- Translate supported configurations into execution plans.
- Execute those plans without an IDE.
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

    runs list
    runs list --json
    runs show <selector> [--json]
    runs plan <selector> [--json]
    runs run <selector> --trust
    runs run <selector> --trust -- arg1 arg2
    runs doctor
    runs doctor --json
    runs --version
    runs --help
    runs <command> --help
    runs help <command>
    runs completion bash
    runs completion zsh

### Selectors

Accept a list number, full textual ID or exact case-sensitive
name in show, plan and run. Use the same ordered inventory in
all three commands, list, doctor, menus and shell completion.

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

For example, `runs show 0` inspects the first entry. `runs run 0`
selects it but requires `runs run 0 --trust` to execute. Missing
trust returns exit 6 with the selected configuration and a
copyable retry command. Preserve the root and launch overrides.
Never echo private program arguments in a diagnostic. When
arguments follow `--`, explain where to insert `--trust`.

### Terminal interaction

When stdin, stdout and stderr are terminals, `runs`, `runs show`
and `runs run` without a selector offer a keyboard-driven picker.
Bare `runs` offers Show, Plan and Run. Support name filtering,
display number, kind, source and compatibility, and explain
blocked choices. Allow cancellation without side effects.
Keep prompts on stderr and preserve child stdin and stdout.
Selecting Run never grants trust. Accept `--trust` only from
the original CLI arguments before `--`. Never prompt for trust.

Explicit selectors, JSON, help, shell completion, other
commands and redirected streams bypass the picker. Missing
required arguments produce exit 2 with command-specific usage,
examples and quoting guidance. `-h` and `--help` work without
a project. No arguments after the program-argument delimiter
are interpreted as CLI flags.

Common options where applicable:

    --root <directory>
    --json
    --java-home <directory>
    --module <gradle-project-path>
    --trust

An explicit --root overrides automatic root discovery.

--module is an invocation-level override for Application
and Spring Boot configurations. It is not persisted to
the repository.

Arguments after -- append to configured program arguments
for Application and Spring Boot configurations. Reject
trailing arguments for build-tool configurations in
Milestone 1.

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

Display the normalized configuration and its diagnostics.

Do not execute repository code.

Distinguish source values, defaults and unresolved values.

### plan

Produce a structured execution plan without executing
repository code or resolving dependencies dynamically.

A plan may contain deferred resolution steps.

Do not pretend that a deferred classpath or JDK is
already resolved.

A plan must identify whether trust is required and
whether static diagnostics block execution.

### run

Require explicit --trust before executing repository
code, including build scripts and wrapper scripts.

Resolve deferred plan steps, validate the resulting
execution plan and execute it.

Inherit stdin, stdout and stderr.

Propagate the final child process exit code where
the platform permits.

Do not offer --json for run in Milestone 1. Child output
must remain available without JSON framing.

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
must work without Gradle, Maven, Java or a trusted repository.

## 6. Repository discovery

Search upward from the current directory for a project
root containing one or more recognized markers:

- .run/
- .idea/runConfigurations/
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

## 7. Milestone 1 source formats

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

Implement the Application vertical slice first.

Do not read private workspace.xml configurations.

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

Redact environment values in show, plan and diagnostics.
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
- Show the source of each generated JVM option in inspection
  and planning. Redact sensitive values in all representations,
  including generated arguments and diagnostics.

Verify execution-relevant defaults such as provided-scope
dependencies, launch optimization and JMX against fixtures.
If a setting, default or conflicting override cannot be
reproduced faithfully, block execution with a diagnostic
that names the field and explains how to resolve it.

## 9. Gradle-backed Application and Spring Boot execution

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

For Milestone 1, support conventional non-JPMS JVM
applications with a main source set.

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

For Application and Spring Boot, select Java in this order.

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

## 12. Security and trust

Repository wrappers and build scripts are executable code.

Even a Gradle classpath query can execute arbitrary
repository build logic.

Therefore:

- list, show, plan, default doctor, help and completion are passive.
- run requires --trust.
- Trust is invocation-scoped for the proof of concept.
- Do not prompt in noninteractive execution.
- Do not persist trust automatically.
- Do not bypass sandbox or OS permissions.
- Do not automatically execute .envrc or shell profiles.
- Do not claim that trust provides sandbox isolation.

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

Example plan response:

    {
      "schemaVersion": 1,
      "configurationId": "intellij:.run/example.run.xml#0",
      "configurationIndex": 0,
      "status": "needs_resolution",
      "requiresTrust": true,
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
    }

JSON commands must emit one valid JSON document on
stdout, including structured errors.

Human-readable logs belong on stderr.

Identifiers must be deterministic and unambiguous.
Names may be used only when they identify exactly one
configuration.

The additive integer `index` in list, doctor and show and
`configurationIndex` in plan are positions in the current
inventory. Always emit zero. Preserve schemaVersion 1 and
the existing textual IDs. JSON never contains menu output.

## 14. Exit codes

CLI-generated exit codes:

- 0: success
- 1: internal or general failure
- 2: invalid CLI usage
- 3: configuration not found or ambiguous
- 4: unsupported or invalid configuration
- 5: required tool or resolution failure
- 6: trust required

For a successfully launched child process, propagate
its exit status instead of remapping it.

Document that child exit codes can overlap CLI codes.

## 15. Acceptance criteria

Milestone 1 is complete when:

- Shared IntelliJ configurations are discovered.
- Duplicate names are handled without guessing.
- Numbers, names and IDs resolve consistently across commands.
- CLI help and diagnostics include usable examples.
- Terminal selection, cancellation and redirected operation
  preserve the trust gate and application streams.
- Bash and Zsh completion work without executing project code.
- list/show/plan produce valid deterministic JSON.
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
- Unsupported settings block execution.
- Missing trust blocks execution.
- Child exit codes propagate.
- Paths containing spaces work.
- Tests cover malformed and ambiguous configurations.
- Linux, macOS and Windows behavior is documented and
  tested wherever runners are available.

## 16. Explicitly deferred

- VS Code launch.json and tasks.json.
- Eclipse .launch files.
- DAP and interactive debugging.
- LSP integration.
- JUnit configuration adapters.
- Maven-backed Application and Spring Boot classpath resolution.
- Android and other plugin types outside section 7.
- JPMS and custom module paths.
- Remote execution and containers.
- Compound configurations.
- Arbitrary shell tasks.
- Persistent trust management.
- A new configuration language.
