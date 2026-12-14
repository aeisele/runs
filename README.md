# runs

Inspect shared IntelliJ run configurations in the shell and launch a Java
Application using its Gradle build. This proof of concept covers milestones
1A–1C. It builds as one Go executable with no third-party Go dependencies.

## Try it

Use Go 1.24 or newer. The included Java demo needs Gradle on PATH and a local
JDK 21 visible to Gradle. It uses only the built-in Java plugin and local
resources. From this checkout, run the following in a POSIX shell.

```sh
go build -o runs ./cmd/runs
(
  cd testdata/gradle-java
  ../../runs list
  ../../runs show Example
  ../../runs plan Example --json
  ../../runs doctor
  ../../runs run Example --trust -- "extra arg"
  ../../runs run Exit42 --trust || echo "exit code $?"
)
```

The [shared XML](testdata/gradle-java/.run/Example.run.xml) supplies four
arguments. The CLI appends the fifth. With `/path/to/fixture` standing for the absolute
fixture directory, expect the following output from the last two commands.

```text
arg[0]=<--message>
arg[1]=<hello world>
arg[2]=<>
arg[3]=</path/to/fixture/data>
arg[4]=<extra arg>
mode=local demo
APP_ENV=development
cwd=/path/to/fixture/work dir
resource=from the runtime classpath
exit code 42
```

Use the built binary to observe child exit codes. `go run` wraps nonzero exits.

## Inspect a project

```sh
./runs --root testdata/gradle-java list --json
./runs show 'intellij:.run/Example.run.xml#0' --root testdata/gradle-java --json
./runs plan Example --root testdata/gradle-java --module : --json
./runs doctor --root testdata/gradle-java --json
./runs list --root testdata/intellij --json
./runs --help
```

- `--root` wins. Otherwise the nearest directory at or above the current
  directory with any marker wins. Markers are `.run/`,
  `.idea/runConfigurations/`, `settings.gradle[.kts]`, `build.gradle[.kts]`,
  `pom.xml` and `.git`. For a nested build, point `--root` at the Gradle root
  containing the shared files.
- Discovery visits only immediate `.idea/runConfigurations/*.xml` and
  `.run/*.run.xml` files in path order, then XML order. It skips private
  `workspace.xml`. Reads are confined with Go's `os.Root`. Symlinked
  configuration directories and XML files are rejected. Limits per file
  are 1 MiB, 10,000 elements and 32 nesting levels.
- IDs use `intellij:<relative/slash/path>#<zero-based-index>`. IDs take
  precedence over exact, case-sensitive display names. An ambiguous name
  returns every matching ID. Try `./runs show Duplicate --root testdata/intellij --json`.
- `list` reports each source and compatibility status. Malformed files produce
  top-level diagnostics without hiding other files. `show` reports normalized
  fields and defaults. `doctor` adds the platform, Java candidates, wrappers
  and installed Gradle and Maven candidates. It does no version probes.
- `plan` checks local prerequisites and reports blockers, trust requirements
  and deferred steps. `needs_resolution` means Gradle must still establish
  project identity, classpath and any deferred Java selection. Unsupported
  and invalid configurations remain inspectable.
- `--json` emits a single schema version 1 document on stdout, including for
  errors. A blocked plan still returns the plan, with a nonzero exit code.
  `run` rejects `--json` so the application owns stdout.

## Trust and execution

Only `run <name-or-id> --trust` may invoke repository code. Trust lasts for
one invocation. Review the build and wrapper first. Even querying a Gradle
project can run arbitrary code with your permissions. There is no isolation.
Passive commands stay passive even with `--trust`. No IDE, shell profile,
tool manager or `.envrc` is started by runs.

A repository `gradlew` takes precedence over `gradle` on PATH. An unusable
wrapper blocks execution. A [Gradle wrapper](https://docs.gradle.org/current/userguide/gradle_wrapper.html)
can download its declared distribution. runs prints a notice before invoking
it and requests that Gradle disable automatic JDK provisioning. Trusted builds
can still access the network, resolve dependencies, write outputs and start
Gradle daemons. Normal build and wrapper console output goes to stderr.

A temporary [init script](internal/gradle/probe.gradle) runs twice. The first
task reports the project graph. The second uses the selected project's
`main.runtimeClasspath` in Gradle order and, for enabled builds, depends on
the main classes task and runtime artifact producers. Both queries use
private temporary JSON files. No user build files are edited. The probe
turns off configuration caching and configuration on demand.

- Module matching compares the IntelliJ name to actual Gradle project names
  and dotted root-qualified project paths, with or without `.main`. An absent
  module requires exactly one eligible project. Ambiguous or unknown names
  fail. `--module :` or `--module :app` on `plan` or `run` selects that project's
  main source set for this invocation.
- Application Java selection uses `--java-home`, then an explicitly enabled
  absolute `ALTERNATIVE_JRE_PATH`, then the project's
  [Gradle Java toolchain](https://docs.gradle.org/current/userguide/toolchains.html).
  Explicit homes must contain executable `bin/java`. Unresolved IDE SDK names
  require `--java-home`. Gradle itself uses its own startup JVM and the parent
  environment. The application-specific overrides apply only to the final JVM.
- The CLI launches Java directly with argument arrays and inherited standard
  streams. Arguments after `--` append literally. Environment values are
  redacted during inspection. Common secret-bearing options such as
  `--token` and `-Ddb.password=…` are masked too. Arbitrary positional secrets,
  paths and build or application output can still be visible.

## Supported IntelliJ subset

The adapter accepts a `ProjectRunConfigurationManager` component or a single
`configuration` element. It recognizes `Application`, an explicit
`MAIN_CLASS_NAME` and an optional `module`. Only standard name, type, factory,
folder, generated-name and non-template metadata are accepted. Unknown
execution settings, attributes and extensions block launch.

| Setting | Behavior |
| --- | --- |
| `VM_PARAMETERS` and `PROGRAM_PARAMETERS` | Whitespace splits outside double quotes. Quoted segments can join a token and `""` preserves an empty argument. Backslash escapes a double quote and is otherwise literal, including in Windows paths. Single quotes are literal. Unclosed quotes fail. |
| JVM flags | Self-contained system properties, common `-X` options, assertions, verbose flags, agents and preview mode. Classpath overrides, module-path options, launcher modes and VM argument files are rejected. |
| Macros | `$PROJECT_DIR$` and `$USER_HOME$` expand inside individual tokens after splitting. Unknown macros and `${…}` interpolation block execution. No shell substitution, globbing or environment expansion. |
| `WORKING_DIRECTORY` | Defaults to the project root. Relative paths resolve there. The directory must exist at planning time. |
| `envs` and `PASS_PARENT_ENVS` | Inherit by default, then overlay the configured names and values. Explicit `false` starts with an empty environment. Windows keys compare case-insensitively. |
| `method v="2"` | Enabled `Make` requests the Gradle build. Disabled steps are skipped. An empty list or disabled Make uses existing outputs, which can be stale or missing. Other enabled steps and unversioned lists block launch. |
| Missing `method` | Assumes the standard Application Make default and reports that assumption on run. Private IDE template customizations are unavailable. |

The initial interpretation follows the [Application settings](https://www.jetbrains.com/help/idea/run-debug-configuration-java-application.html),
[IntelliJ argument parser](https://github.com/JetBrains/intellij-community/blob/master/platform/util/src/com/intellij/util/execution/ParametersListUtil.java)
and [before-launch task reader](https://github.com/JetBrains/intellij-community/blob/master/platform/execution-impl/src/com/intellij/execution/impl/RunManagerImpl.kt).

## Exit codes

| CLI code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General failure, including process startup |
| 2 | Invalid usage |
| 3 | Missing or ambiguous configuration |
| 4 | Unsupported or invalid configuration |
| 5 | Tool or resolution failure |
| 6 | Trust required |

Once Java starts, its normal exit status passes through, including values
that overlap CLI codes. Interrupt handling targets the immediate process.
Process-tree termination and long-command argument files are unresolved.

## Verification and limits

```sh
go test ./...
go vet ./...
RUNS_GRADLE_TEST=1 go test -count=1 -v ./cmd/runs
```

The opt-in test builds the CLI, copies fresh sources into a directory with
spaces, and uses a recording `gradlew` script that delegates to real
`gradle --offline`. It checks output, wrapper use, the launcher override,
disabled Make, JPMS rejection and exit 42. The ordinary suite includes
recording scripts for passive commands and the trust gate.

Tested on Linux amd64 with Go 1.27.4 and OpenJDK 21, using Gradle 9.9.3
and a separate generated-wrapper smoke test with Gradle 9.2.1. Other Gradle
versions are unverified. macOS and Windows runtime behavior is unverified.
Windows batch wrappers are detected and rejected pending a safe adapter.

This slice targets conventional non-modular Gradle JVM main source sets.
Kotlin and multi-project runtime behavior still need real fixture validation.
There is no support for JPMS, composite builds, custom IntelliJ classpaths,
other source sets, compound or plugin configurations, Gradle task or Maven
goal execution, or Maven-backed Application resolution.
