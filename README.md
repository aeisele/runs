# runs

Run an IntelliJ run configuration from the terminal. `runs` launches Java,
Kotlin and Spring Boot applications and JUnit tests through the project's
Gradle runtime classpath, optionally under a local debugger. It can also
invoke configured Gradle tasks and Maven goals. The CLI builds as one Go
executable. Its only dependency is `golang.org/x/sys` for terminal control.
No IDE is required.

## Choose a configuration

With `runs` on PATH, start in the directory containing your shared configurations.

```sh
runs list
runs show 0
runs plan 0
runs run 0 --trust
```

The first entry is **0**. Numbers follow the file and XML order of the
complete list, including blocked configurations. They can change when files
change or you select another root. For scripts, use a full ID such as
`'intellij:.run/Example.run.xml#0'`. Its suffix is the position *in that file*.
An all-digit selector always means a list number, so use the full ID for
numeric names. Quote names containing spaces, as in `runs show "My App"`.

At a terminal, type `runs` to browse. ↑ and ↓ move, Home, End and the page
keys jump, ← → and Tab switch between Show, Plan, Run and Debug, and Enter
confirms. Type `/` to filter by name, `b` to show only runnable entries,
digits to jump to a number, and Esc, `q` or Ctrl-C to back out. Filtering
keeps the original numbers. `runs show`,
`runs run --trust` and `runs debug --trust` open the same picker for one
action. The picker never grants trust. Without the command-line flag,
choosing Run prints the selected entry and a retry command. There are no
prompts for explicit selectors, JSON, redirected streams, `TERM=dumb` or
completion. See `runs show --help` or `runs help run` for more examples.

### Tab completion

Run the matching command in your shell. To keep it enabled, add the same
line to your shell startup file. In Zsh, initialize `compinit` first.

```sh
# Bash
eval "$(runs completion bash)"

# Zsh
autoload -Uz compinit && compinit
source <(runs completion zsh)
```

Completion suggests commands, flags, numbers, unique names and full IDs.
It honors `--root`, stops after `--` and uses passive discovery only.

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

The other examples use real build tools and may download dependencies. Run
from the repository root with JDK 21, Gradle and Maven on PATH.

```sh
./runs --root testdata/gradle-kotlin run Greeting --trust
./runs --root testdata/gradle-multi run Ambiguous --module :app --trust
./runs --root testdata/gradle-spring show Profiles --json
./runs --root testdata/gradle-spring run Profiles --trust
./runs --root testdata/gradle-tasks run Record --trust
./runs --root testdata/maven run Resources --trust
```

`Profiles` reports `profiles=dev,local`, `resource=local`, `value=from XML`
and `cli=argument` using Spring's Environment. `Record` writes
`testdata/gradle-tasks/build/observed.txt`. `Resources` writes
`testdata/maven/target/classes/observed.txt`.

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
  `pom.xml` and `.git`, plus `.idea/workspace.xml` with `--workspace`. For a
  nested build, point `--root` at the Gradle root containing the shared files.
- Discovery visits only immediate `.idea/runConfigurations/*.xml` and
  `.run/*.run.xml` files in path order, then XML order. It reads the private
  `.idea/workspace.xml` only with `--workspace`. Reads are confined with
  Go's `os.Root`. Symlinked configuration directories and XML files are
  rejected. Limits per file are 1 MiB, 10,000 elements and 32 nesting levels.
- IDs use `intellij:<relative/slash/path>#<zero-based-index>`. Full IDs take
  precedence over exact, case-sensitive display names. An ambiguous name
  returns every matching ID. Try `./runs show Duplicate --root testdata/intellij --json`.
- `list` reports each source and compatibility status. Malformed files produce
  top-level diagnostics without hiding other files. `show` reports normalized
  fields and defaults. `doctor` adds the platform, Java candidates, wrappers
  and installed Gradle and Maven candidates. It does no version probes.
- `plan` checks local prerequisites and reports blockers, trust requirements
  and deferred steps. `supported` means the build invocation can be translated
  statically. The tool, dependencies and build can still fail.
  `needs_resolution` means Gradle must still establish
  project identity, classpath and any deferred Java selection. Unsupported
  and invalid configurations remain inspectable.
- `--json` emits a single schema version 1 document on stdout, including for
  errors. A blocked plan still returns the plan, with a nonzero exit code.
  `list`, `doctor` and `show` include `index` alongside `id`. Plans include
  `configurationIndex` and `configurationId`. `run` rejects `--json` so
  the application owns stdout.

## Trust and execution

Only a Run action with explicit `--trust` may invoke repository code. Trust lasts for
one invocation. Review the build and wrapper first. Even querying a Gradle
project can run arbitrary code with your permissions. There is no isolation.
Passive commands stay passive even with `--trust`. No IDE, shell profile,
tool manager or `.envrc` is started by runs.

The repository's `gradlew` or `mvnw` takes precedence over `gradle` or `mvn`
on PATH. On Windows the wrapper names are `gradlew.bat` and `mvnw.cmd`.
An unusable wrapper blocks execution. Wrappers can download their declared
distributions. The CLI prints a notice before invoking a wrapper. Trusted
builds can access the network, resolve dependencies, write outputs and
start daemons. Gradle runtime probes request that automatic JDK provisioning
be disabled and send build output to stderr. Configured build commands and
applications inherit all three standard streams.

### Application and Spring Boot execution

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
- JVM selection uses `--java-home`, then an explicitly enabled
  absolute `ALTERNATIVE_JRE_PATH`, then the project's
  [Gradle Java toolchain](https://docs.gradle.org/current/userguide/toolchains.html).
  Explicit homes must contain executable `bin/java`. Unresolved IDE SDK names
  require `--java-home`. Gradle itself uses its own startup JVM and the parent
  environment. The application-specific overrides apply only to the final JVM.
- The CLI launches Java directly with argument arrays and inherited standard
  streams. Arguments after `--` append literally. Environment values are
  redacted during inspection. Common secret-bearing options such as
  `--token`, `-Ddb.password=…` and URLs containing credentials are masked
  on a best-effort basis. Positional secrets, custom option names, paths,
  process listings and build or application output can still expose values.

## Supported IntelliJ subset

The adapter accepts a `ProjectRunConfigurationManager` component or a single
`configuration` element. An `Application` supplies `MAIN_CLASS_NAME` and
optionally a `module`. Kotlin requires the actual generated JVM class, including
any `@file:JvmName` override. Unknown execution settings, attributes and
extensions block launch unless you [ignore them](#ignoring-unsupported-settings).
Recognized IDE metadata includes coverage pattern filters and the editor's
environment variables control.

### Ignoring unsupported settings

`runs list` shows a configuration as `ignorable` when it is blocked only by
settings that can be dropped while the rest still describes a complete
launch. Examples are an unknown option, element or attribute, an extra
before-launch step, a JUnit fork or repeat setting, a build tool's VM
options or an inherited workspace template. Add `--ignore-unsupported` to
`plan`, `run` or `debug`, or start the picker with it, to launch such an
entry without those settings. Every dropped setting is printed on stderr
before anything runs. `plan --json` reports `"ignoreUnsupported": true` and
lists the dropped settings as diagnostics with severity `warning`. The flag
is never implied. Unknown types, invalid fields, unknown macros, JUnit
selectors other than class and method, and JVM options that replace the
launch always block.

```sh
runs list
runs run 0 --trust --ignore-unsupported
```

### Shared JVM settings

| Setting | Behavior |
| --- | --- |
| `VM_PARAMETERS` and `PROGRAM_PARAMETERS` | Whitespace splits outside double quotes. Quoted segments can join a token and `""` preserves an empty argument. Backslash escapes a double quote and is otherwise literal, including in Windows paths. Single quotes are literal. Unclosed quotes fail. |
| JVM flags | Passed to java unchanged, including `--add-opens`, `--add-exports`, `--add-reads`, `--add-modules`, `--enable-native-access` and `--limit-modules` with a separate value. Options that replace the planned launch block it: `-cp`, `-jar`, `-m`, module paths, `--source`, version and help modes, `-Xbootclasspath`, `@argfiles` and bare words, which java would take as the main class. |
| Macros | `$PROJECT_DIR$` and `$USER_HOME$` expand inside individual tokens after splitting. Unknown macros and `${…}` interpolation block execution. No shell substitution, globbing or environment expansion. |
| `WORKING_DIRECTORY` | Defaults to the project root. Relative paths resolve there. The directory must exist at planning time. |
| `envs` and `PASS_PARENT_ENVS` | Inherit by default, then overlay the configured names and values. Explicit `false` starts with an empty environment. Windows keys compare case-insensitively. |
| `method v="2"` | Enabled `Make` requests the Gradle build. Disabled steps are skipped. An empty list or disabled Make uses existing outputs, which can be stale or missing. Other enabled steps and unversioned lists block launch unless ignored, which skips them. |
| Missing `method` | Assumes the standard Application Make default and reports that assumption on run. Private IDE template customizations are unavailable. |

The initial interpretation follows the [Application settings](https://www.jetbrains.com/help/idea/run-debug-configuration-java-application.html),
[IntelliJ argument parser](https://github.com/JetBrains/intellij-community/blob/master/platform/util/src/com/intellij/util/execution/ParametersListUtil.java)
and [before-launch task reader](https://github.com/JetBrains/intellij-community/blob/master/platform/execution-impl/src/com/intellij/execution/impl/RunManagerImpl.kt).

### Spring Boot

`SpringBootApplicationConfigurationType` maps to `spring_boot`. The launcher
uses the recorded `SPRING_BOOT_MAIN_CLASS` directly. A generic Application
starting Spring keeps its Application settings. See the [Spring XML fixtures](testdata/gradle-spring/.run)
and [IntelliJ's Spring Boot options](https://www.jetbrains.com/help/idea/run-debug-configuration-spring-boot.html).

| IntelliJ setting | Translation |
| --- | --- |
| `ACTIVE_PROFILES` | One ordered `-Dspring.profiles.active=…` when nonblank. |
| `additionalParameters/param` | Enabled property rows become separate `-Dkey=value` arguments, including empty values. |
| `DEBUG_MODE` | Enables Spring's `-Ddebug` property. No debugger is started. |
| `ENABLE_LAUNCH_OPTIMIZATION`, `ENABLE_JMX_AGENT` | Validated but not translated. IntelliJ uses them for faster restarts from the IDE and for its Actuator tab. Their flags would disable bytecode verification with a warning on current JDKs and expose all management endpoints over JMX. |
| `INCLUDE_PROVIDED_SCOPE` | Defaults on. If enabled, nonempty Gradle compile-only dependencies such as Lombok block launch because their IDE classpath order is unknown. `--ignore-unsupported` launches on the runtime classpath alone and says so. |

`show` and `plan` identify generated options by index in `application.springBoot.generatedVmOptions` or the JVM
plan step's `springBoot.generatedVmOptions`. Competing generated JVM settings
block execution. Program arguments and environment variables remain separate
so Spring can apply its own precedence rules.

### JUnit

A `JUnit` configuration runs one test class (`TEST_OBJECT` `class`) or one
zero-argument test method (`method`), named by `MAIN_CLASS_NAME` and
`METHOD_NAME`. Methods inherited from a superclass are found. Package,
pattern, directory and tag selections always block launch, so a selection is
never broadened. Custom search scopes, forks, repeats and program arguments
block too, but `--ignore-unsupported` can drop them.

After `--trust`, Gradle builds and resolves the `test` runtime classpath of
the matching project. Module names may end in `.test`. The CLI then starts a
small embedded launcher in Java's source-file mode on that classpath. It uses
the project's own JUnit Platform launcher and engines, so the test runtime
must include `org.junit.platform:junit-platform-launcher` and the selected
Java must be a full JDK 11 or newer. JVM options, environment, working
directory, JDK and Make apply as for an Application. Missing prerequisites
(`E_JUNIT_JDK`, `E_JUNIT_RUNTIME`), no matching test (`E_JUNIT_NO_MATCH`)
and test failures are reported distinctly, all with a nonzero exit status.
A failed or empty selection is never retried more broadly.

### Gradle tasks and Maven goals

- For `GradleRunConfiguration`, use the configured `externalProjectPath`,
  ordered `taskNames` and tokenized `scriptParameters`. An explicit leading
  task in the latter can supply an empty task list. Test-mode runs and
  custom Gradle VM settings are unsupported.
- For `MavenRunConfiguration`, use `workingDirPath`, Maven properties,
  `cmdOptions`, optional POM and project selectors, profile activations
  and the ordered `goals` list. IDE JRE selections, nonempty custom VM
  options and workspace dependency resolution block launch.
- The nearest wrapper between the configured directory and selected root
  wins for nested builds. A build command must specify its own targets.
  Enabled before-launch tasks, `--java-home`, `--module` and trailing CLI
  arguments are rejected. The plan includes the executable, argument array,
  directory and environment policy in an `invoke_gradle` or `invoke_maven` step.

## Private configurations

Configurations that were never shared live in `.idea/workspace.xml`. Add
`--workspace` to any command to include them. Without the flag the file is
never read, and it is never written. Only configurations of the
`RunManager` component are decoded. Editor state, recent-run lists and
templates are skipped. Entries are labelled private (saved or temporary) and
get IDs such as `intellij:.idea/workspace.xml#3`, where the suffix also counts
template slots. They sort between `.idea/runConfigurations` and `.run`, so
`--workspace` can shift list numbers. Repeat it on every command, including
the retry with `--trust`. A private entry without its own before-launch list
is blocked when the workspace holds a template of the same type, because it
could inherit the template's tasks.

## Debugging

`runs debug <selector> --trust` starts an Application, Spring Boot or JUnit
JVM with a JDWP listener on `127.0.0.1:5005` and waits for a debugger before
running any code. Use `--port N` for another port and `--no-suspend` to start
right away. Attach from your editor or with
`jdb -connect com.sun.jdi.SocketAttach:hostname=127.0.0.1,port=5005`. The
shorter `jdb -attach 127.0.0.1:5005` uses shared memory on Windows and
fails there.
The CLI never starts a debugger itself. `runs plan <selector> --debug` shows
the added `-agentlib:jdwp=…` option without running anything. Build-tool
configurations and configurations that already load a JDWP agent are
rejected. Any local process can connect to the listener, so debug only on
a trusted host.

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

Once Java or a configured build tool starts, its normal exit status passes
through, including values that overlap CLI codes. On Unix an interrupt
is forwarded to the immediate child with a three-second grace period.
On Windows cancellation targets the immediate process. Descendant processes
and build daemons may survive.

### Windows and command length

Native Windows commands quote wildcard arguments to preserve literal
`*` and `?` for Java. Batch wrappers run via the system `cmd.exe` with
AutoRun and delayed expansion disabled. The adapter rejects UNC working
directories, empty arguments, quotes, control characters, trailing
backslashes and batch metacharacters such as `%`, `!`, `^`, `&`, `|`, `<`,
`>` and parentheses. This also excludes Maven's `!profile` syntax via batch.
It limits the complete batch line to 8,191 UTF-16 units and native lines to
32,767 including the terminator. Oversize commands fail explicitly.
There is no argument-file fallback.

## Verification and limits

```sh
go test ./...
go vet ./...
go test -race ./...
go build -o runs ./cmd/runs
python3 scripts/test-terminal.py ./runs
RUNS_GRADLE_TEST=1 go test -count=1 -v ./cmd/runs
RUNS_GRADLE_TEST=1 RUNS_INTEGRATION=1 go test -timeout 15m -count=1 -v ./cmd/runs
scripts/build-release
```

The terminal test uses Python 3 and a Unix pseudo-terminal. It sends real
keystrokes to the picker, resizes the terminal and checks filtering,
cancellation, screen restoration, `TERM=dumb`, the trust gate and child
stdin. It also drives Tab completion in Bash and Zsh and skips a shell that
is not installed.

The offline opt-in test builds the CLI, copies fresh sources into a directory with
spaces, and uses a recording `gradlew` script that delegates to real
`gradle --offline`. It checks output, wrapper use, the launcher override,
disabled Make, JPMS rejection and exit 42. The ordinary suite includes
recording scripts for passive commands and the trust gate.

The network suite requires JDK 21 and Gradle and Maven on PATH. It downloads
plugins, dependencies and wrapper distributions in the course of testing.
It checks Kotlin, multi-project classpath order, toolchains, Spring Boot,
JUnit class, method and inherited-method selection, a `jdb` debugger attach
and generated Gradle 9.2.1 and Maven 3.10.2 wrappers against direct commands.
The [CI workflow](.github/workflows/ci.yml) runs unit and integration jobs.
On Linux, the release script requires Bash, Go, tar, zip and sha256sum.
It writes archives and verified SHA-256 checksums under `dist/` for Linux
and macOS on amd64 and arm64, plus Windows amd64.

This proof of concept targets conventional non-modular Gradle JVM main
source sets. JPMS, composite builds, custom IntelliJ classpaths, other source
sets, compound configurations, other plugin types and Maven-backed JVM
classpath resolution remain outside this subset. CI runs the unit and
integration suites on Linux, macOS (Intel) and Windows, all on amd64. The
arm64 archives are cross-compiled only.

Nonempty Gradle [WAR provided dependencies](https://docs.gradle.org/current/userguide/war_plugin.html)
block JVM launches with either provided-scope setting. They can already be on
the runtime classpath, and removing them safely requires more information
about the IDE's dependency scopes.
