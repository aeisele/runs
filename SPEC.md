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
    runs show <name-or-id>
    runs show <name-or-id> --json
    runs plan <name-or-id>
    runs plan <name-or-id> --json
    runs run <name-or-id> --trust
    runs run <name-or-id> --trust -- arg1 arg2
    runs doctor
    runs doctor --json
    runs --version
    runs --help

Common options where applicable:

    --root <directory>
    --json
    --java-home <directory>
    --module <gradle-project-path>
    --trust

An explicit --root overrides automatic root discovery.

--module is an invocation-level override for Application
configurations. It is not persisted to the repository.

Arguments after -- append to configured program arguments
for Application configurations. For build-tool
configurations, reject trailing arguments in Milestone 1.

## 5. Command semantics

### list

Discover configurations and show:

- Stable identifier
- Display name
- Source format and file
- Configuration kind
- Support status
- Blocking diagnostics, if any

Sort deterministically.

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
2. Gradle, containing explicitly configured tasks.
3. Maven, containing explicitly configured goals.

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

## 9. Gradle-backed Application execution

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

Maven-backed Application classpath resolution is deferred.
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

Application Java selection:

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

- list, show, plan and default doctor are passive.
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
- list/show/plan produce valid deterministic JSON.
- Passive commands never execute repository code.
- A Java Gradle Application launches successfully.
- A Kotlin Gradle Application launches successfully.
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
- Maven-backed Application classpath resolution.
- Android, Spring Boot-specific and other plugin types.
- JPMS and custom module paths.
- Remote execution and containers.
- Compound configurations.
- Arbitrary shell tasks.
- Persistent trust management.
- A new configuration language.
