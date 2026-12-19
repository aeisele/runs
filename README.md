# runs

Run your IntelliJ run configurations from the terminal, without the IDE.
`runs` reads the configurations that a project shares in `.run/` or
`.idea/runConfigurations/`, lists the commands it will start and starts them
when you confirm. It launches applications and JUnit tests on the project's
Gradle runtime classpath, optionally with a debugger port. A
[Neovim plugin](#neovim) and a [skill for coding agents](#coding-agents) are
included.

![Listing, inspecting and running Spring Petclinic configurations from the shell, the interactive picker and Neovim](doc/demo.gif)

The recording uses [Spring Petclinic](https://github.com/spring-projects/spring-petclinic)
with four run configurations added for the demo. Long waits are sped up.

## What works

This is an early proof of concept for JVM projects built with Gradle.

| Configuration | Support |
| --- | --- |
| IntelliJ Application | Run and debug in Gradle projects. |
| IntelliJ Spring Boot | Run and debug in Gradle projects. Compile-only dependencies such as Lombok [block the launch](#spring-boot) unless you turn off `INCLUDE_PROVIDED_SCOPE` or add `--ignore-unsupported`. |
| IntelliJ JUnit | Run and debug one test class or method in Gradle projects. |
| IntelliJ Gradle and Maven | Run the configured tasks or goals. No debugging. |
| IntelliJ Kotlin | Listed, but cannot run. Use an Application configuration with the [generated main class](#supported-intellij-subset). |
| Other IntelliJ types, such as Compound | Listed, but cannot run. |
| Eclipse `.launch` and VS Code `launch.json` | Not read. Both are planned ([Eclipse](https://github.com/aeisele/runs/issues/3), [VS Code](https://github.com/aeisele/runs/issues/2)). |

Application, Spring Boot and JUnit configurations do not run in Maven projects
yet. CI covers Linux, macOS on Intel and Windows, all on amd64. It does not
cover arm64, which includes Apple silicon. Planned work is in the
[issues](https://github.com/aeisele/runs/issues).

## Install

With Go 1.24 or newer:

```sh
go install github.com/aeisele/runs/cmd/runs@latest
```

This installs one executable into `GOBIN`, or `$(go env GOPATH)/bin` if that is
not set. Put the directory on PATH. The only Go dependency is
`golang.org/x/sys` for terminal control. To build from a checkout, see
[Try it](#try-it).

Without Go, download the archive for your platform from the
[releases](https://github.com/aeisele/runs/releases), check it against
`SHA256SUMS` and put the executable on PATH. The executables are not signed by
a registered developer, so macOS and Windows can warn about a downloaded copy.

Launches also need the project's Gradle or Maven wrapper, or the build tool on
PATH, and a JDK.

Versions follow [Semantic Versioning](https://semver.org/). Before 1.0.0, a new
minor version can contain incompatible changes, which its release notes name.
[SPEC.md](SPEC.md#17-versions) lists what the version covers.

## Choose a configuration

Start in the directory containing your shared configurations.

```sh
runs list
runs show 0
runs run 0
```

`runs run 0` lists the commands it will start and asks `Run? [Y/n]` before
starting them. Scripts and [coding agents](#coding-agents) add `--batch`. See
[Run and debug](#run-and-debug).

The first entry is **0**. Numbers follow the file and XML order of the
complete list, including blocked configurations. They can change when files
change or you select another root. For scripts, use a full ID such as
`'intellij:.run/Example.run.xml#0'`. Its suffix is the position *in that file*.
An all-digit selector always means a list number, so use the full ID for
numeric names. Quote names containing spaces, as in `runs show "My App"`.

At a terminal, type `runs` to browse. ↑ and ↓ move, Home, End and the page
keys jump, ← → and Tab switch between Show, Run and Debug, and Enter
confirms. Type `/` to filter by name, `b` to show only entries the
selected action can start, digits to jump to a number, and Esc, `q` or
Ctrl-C to back out. Filtering keeps the original numbers. Two keys switch
flags for this session, starting from the command line: `w` includes
[private configurations](#private-configurations) as `--workspace` does, and
`i` [ignores unsupported settings](#ignoring-unsupported-settings) as
`--ignore-unsupported` does. `runs show` has no `i`. The picker also opens
without any shared configuration, so `w` can look for private ones. `runs show`,
`runs run` and `runs debug` open the same picker for one action. Choosing
Run or Debug leads to the same summary and question as a selector on the
command line. There is no picker for explicit selectors, JSON, `--batch`,
redirected streams, `TERM=dumb` or completion. See `runs show --help` or
`runs help run` for more examples.

### Colors and wrapping

At a terminal, runs colors its output and wraps long lines to the window.
Commands break only between arguments, and each broken line ends with `\`, or
a backtick on Windows. If the list is wider than the window, the full ID and
details move below the name. Redirected output is plain and unwrapped, decided for stdout
and stderr separately. Set `NO_COLOR=1` to turn colors off. `TERM=dumb` does
the same. Use `--json` rather than the text layout in scripts. The output of
builds and applications is passed through unchanged.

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
resources. From this checkout, run the following in a POSIX shell. Without
make, build with `go build -o runs ./cmd/runs`.

```sh
make
(
  cd testdata/gradle-java
  ../../runs list
  ../../runs show Example
  ../../runs show Example --json
  ../../runs doctor
  ../../runs run Example --batch -- "extra arg"
  ../../runs run Exit42 --batch || echo "exit code $?"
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
./runs --root testdata/gradle-kotlin run Greeting
./runs --root testdata/gradle-multi run Ambiguous --module :app
./runs --root testdata/gradle-spring show Profiles --json
./runs --root testdata/gradle-spring run Profiles
./runs --root testdata/gradle-tasks run Record
./runs --root testdata/maven run Resources
```

`Profiles` reports `profiles=dev,local`, `resource=local`, `value=from XML`
and `cli=argument` using Spring's Environment. `Record` writes
`testdata/gradle-tasks/build/observed.txt`. `Resources` writes
`testdata/maven/target/classes/observed.txt`.

## Inspect a project

```sh
./runs --root testdata/gradle-java list --json
./runs show 'intellij:.run/Example.run.xml#0' --root testdata/gradle-java --json
./runs show Example --root testdata/gradle-java --json
./runs doctor --root testdata/gradle-java --json
./runs list --root testdata/intellij --json
./runs --help
```

- `--root` wins. Otherwise the nearest directory at or above the current
  directory with any marker wins. Markers are `.run/`,
  `.idea/runConfigurations/`, `settings.gradle[.kts]`, `build.gradle[.kts]`,
  `pom.xml` and `.git`, plus `.idea/workspace.xml` with `--workspace` or
  after `w` in the picker. For a
  nested build, point `--root` at the Gradle root containing the shared files.
- Discovery visits only immediate `.idea/runConfigurations/*.xml` and
  `.run/*.run.xml` files in path order, then XML order. It reads the private
  `.idea/workspace.xml` only with `--workspace` or after `w` in the picker.
  Reads are confined with
  Go's `os.Root`. Symlinked configuration directories and XML files are
  rejected. Limits per file are 1 MiB, 10,000 elements and 32 nesting levels.
- IDs use `intellij:<relative/slash/path>#<zero-based-index>`. Full IDs take
  precedence over exact, case-sensitive display names. An ambiguous name
  returns every matching ID. Try `./runs show Duplicate --root testdata/intellij --json`.
- `list` reports each source and compatibility status. Malformed files produce
  top-level diagnostics without hiding other files. `show` reports normalized
  fields and defaults. `doctor` adds the platform, Java candidates, wrappers
  and installed Gradle and Maven candidates. It does no version probes.
- `show` also checks local prerequisites and prints the steps `run` would
  take, or why it is blocked. `supported` means the build invocation can be
  translated statically. The tool, dependencies and build can still fail.
  `needs_resolution` means Gradle must still establish
  project identity, classpath and any deferred Java selection. Unsupported
  and invalid configurations remain inspectable.
- `--json` emits a single schema version 1 document on stdout, including for
  errors. `show --json` adds a `launch` object with `blocked`, the `steps` and
  launch `diagnostics` such as a missing build tool. It exits 0 even when the
  launch is blocked. `list`, `doctor` and `show` include `index` alongside
  `id`. `run` rejects `--json` so the application owns stdout.

## Run and debug

`runs run` and `runs debug` work like the Run and Debug buttons of an IDE.
Before starting anything, they print on stderr each process they will start,
in order. This is the Gradle query or configured build command, then the
final `java` command with its arguments, working directory and the names of
changed environment variables. Values that Gradle determines during the
launch, the runtime classpath and usually the Java executable, appear as
placeholders. Then runs asks:

```text
Run [0] Example  ·  Application  ·  intellij:.run/Example.run.xml#0

  1. Gradle finds the project of module example.main, builds its main classes,
     resolves the main runtime classpath and selects Java
     Command      /usr/bin/gradle
                  with a temporary init script, run twice
     Directory    /path/to/fixture
     Environment  inherited

  2. Java starts example.Main
     Command      <java selected by Gradle> '-Dmode=local demo' -cp \
                  <main runtime classpath> example.Main --message \
                  'hello world' '' /path/to/fixture/data
     Directory    /path/to/fixture/work dir
     Environment  inherited, sets APP_ENV

Run? [Y/n]
```

Enter, `y` or `Y` starts the launch. Any other key, such as `n`, Esc or Ctrl-C,
or end of input cancels, starts nothing and exits 1. Keys typed before the
question appears are discarded, so they cannot answer it. The answer is a
single key, so everything typed afterwards reaches the application. Only
stdin and stderr must be terminals, so `runs run 0 | tee log` still asks.
`TERM=dumb` works. Quotes in the summary are for reading. Arguments are
always passed as an array, never through a shell, except that Windows runs
`.bat` and `.cmd` wrappers through `cmd.exe` as described under
[Windows and command length](#windows-and-command-length). Environment
values are never printed, and common secret-bearing options are masked as
described below.

Scripts and coding agents add `--batch`. runs then prints the same summary
and starts without asking. `--quiet` hides the summary and other notices but
not dropped settings, warnings or errors. Without `--batch` and without a
terminal to answer on, `run` and `debug` start nothing and exit 2. runs never
guesses batch mode from redirected streams. `runs show` prints the same steps
without running anything.

Confirming runs repository code with your permissions: build scripts,
wrappers and the application. Even querying a Gradle project runs arbitrary
build logic. There is no isolation, and confirmations are not remembered.
`list`, `show`, `doctor`, help and completion never run project code. No IDE,
shell profile, tool manager or `.envrc` is started by runs.

### Build tools

The repository's `gradlew` or `mvnw` takes precedence over `gradle` or `mvn`
on PATH. On Windows the wrapper names are `gradlew.bat` and `mvnw.cmd`.
An unusable wrapper blocks execution. Wrappers can download their declared
distributions, which the summary notes. Builds can access the network, resolve dependencies, write outputs and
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
  fail. `--module :` or `--module :app` on `run` or `debug` selects that project's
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
  `--token`, `-Ddb.password=…`, `Authorization:` headers and URLs
  containing credentials or parameters such as `client_secret` are masked
  on a best-effort basis. Positional secrets, custom option names, paths,
  process listings and build or application output can still expose values.

## Supported IntelliJ subset

The adapter accepts a `ProjectRunConfigurationManager` component or a single
`configuration` element. An `Application` supplies `MAIN_CLASS_NAME` and
optionally a `module`. For Kotlin, name the generated JVM class, such as
`demo.GreetingKt` for `Greeting.kt`, or the name set with `@file:JvmName`.
IntelliJ's own Kotlin type, `JetRunConfigurationType`, is unsupported. Unknown
execution settings, attributes and extensions block launch unless you
[ignore them](#ignoring-unsupported-settings).
Recognized IDE metadata includes coverage pattern filters and the editor's
environment variables control.

### Ignoring unsupported settings

`runs list` shows a configuration as `ignorable` when it is blocked only by
settings that can be dropped while the rest still describes a complete
launch. Examples are an unknown option, element or attribute, an extra
before-launch step, a JUnit fork or repeat setting, a build tool's VM
options or an inherited workspace template. Add `--ignore-unsupported` to
`run` or `debug`, or press `i` in the picker, to launch such an entry
without those settings. The launch summary lists every dropped setting
before anything runs, and `--quiet` does not hide them. Each dropped
before-launch task is listed on its own line, such as
`[method#1/RunConfigurationTask]`, where the number is the task's
position in the list, counted from 0. The flag is never
implied. Unknown types, invalid fields, unknown macros, JUnit
selectors other than class and method, and JVM options that replace the
launch always block.

```sh
runs list
runs run 0 --ignore-unsupported
```

### Shared JVM settings

| Setting | Behavior |
| --- | --- |
| `VM_PARAMETERS` and `PROGRAM_PARAMETERS` | Whitespace splits outside double quotes. Quoted segments can join a token and `""` preserves an empty argument. Backslash escapes a double quote and is otherwise literal, including in Windows paths. Single quotes are literal. Unclosed quotes fail. |
| JVM flags | Passed to java unchanged, including `--add-opens`, `--add-exports`, `--add-reads`, `--add-modules`, `--enable-native-access` and `--limit-modules` with a separate value. Options that replace the planned launch block it: `-cp`, `-jar`, `-m`, module paths, `--source`, version and help modes, `-Xbootclasspath`, `@argfiles` and bare words, which java would take as the main class. |
| Macros | `$PROJECT_DIR$` and `$USER_HOME$` expand inside individual tokens after splitting. Unknown macros and `${…}` interpolation block execution. No shell substitution, globbing or environment expansion. |
| `WORKING_DIRECTORY` | Defaults to the project root. Relative paths resolve there. The directory must exist before launch. |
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

`show` identifies generated options by index in `application.springBoot.generatedVmOptions` and in the
`launch_jvm` step's `springBoot.generatedVmOptions`. Competing generated JVM settings
block execution. Program arguments and environment variables remain separate
so Spring can apply its own precedence rules.

### JUnit

A `JUnit` configuration runs one test class (`TEST_OBJECT` `class`) or one
zero-argument test method (`method`), named by `MAIN_CLASS_NAME` and
`METHOD_NAME`. Methods inherited from a superclass are found. Package,
pattern, directory and tag selections always block launch, so a selection is
never broadened. Custom search scopes, forks, repeats and program arguments
block too, but `--ignore-unsupported` can drop them.

When launched, Gradle builds and resolves the `test` runtime classpath of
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
  options and workspace dependency resolution block launch unless
  [ignored](#ignoring-unsupported-settings).
- The nearest wrapper between the configured directory and selected root
  wins for nested builds. A build command must specify its own targets.
  Enabled before-launch tasks block launch unless ignored. `--java-home`,
  `--module` and trailing CLI arguments are rejected. The launch summary and
  `show` include the executable, argument array, directory and environment
  policy. `show --json` has them in an `invoke_gradle` or `invoke_maven` step.

## Private configurations

Configurations that were never shared live in `.idea/workspace.xml`. Add
`--workspace` to any command to include them, or press `w` in the picker.
Without either the file is never read, and it is never written. Only configurations of the
`RunManager` component are decoded. Editor state, recent-run lists and
templates are skipped. Entries are labelled private (saved or temporary) and
get IDs such as `intellij:.idea/workspace.xml#3`, where the suffix also counts
template slots. They sort between `.idea/runConfigurations` and `.run`, so
`--workspace` can shift list numbers. Repeat it on every command that uses
a list number, also one you saw in the picker after pressing `w`. The file
also marks a project root, so either choice can select a nearer root. A private entry without its own before-launch list
is blocked when the workspace holds a template of the same type, because it
could inherit the template's tasks.

## Debugging

`runs debug <selector>` starts an Application, Spring Boot or JUnit
JVM with a JDWP listener on `127.0.0.1:5005` and waits for a debugger before
running any code. Use `--port N` for another port and `--no-suspend` to start
right away. Attach from your editor or with
`jdb -connect com.sun.jdi.SocketAttach:hostname=127.0.0.1,port=5005`. The
shorter `jdb -attach 127.0.0.1:5005` uses shared memory on Windows and
fails there.
The CLI never starts a debugger itself. The launch summary shows the added
`-agentlib:jdwp=…` option and an attach command before anything starts. Build-tool
configurations and configurations that already load a JDWP agent are
rejected. Any local process can connect to the listener, so debug only on
a trusted host.

## Neovim

This repository is also a plugin for Neovim 0.11 or newer. With lazy.nvim and
Go, the following installs the plugin and builds the CLI it uses:

```lua
{ "aeisele/runs", build = "go build ./cmd/runs" }
```

With another plugin manager or a local checkout on `runtimepath`, put `runs` on
PATH or run `make` in the checkout. There is no setup call.

| Command | Effect |
| --- | --- |
| `:Runs run` | Choose a configuration with `vim.ui.select` and run it in a terminal window. |
| `:Runs debug` | The same with a debugger port. Attaches nvim-dap if it has a `java` adapter, as with nvim-jdtls. |
| `:Runs show` | Show the settings and what running it starts. |
| `:Runs last` | Repeat the latest launch. `:Runs! last` stops it first if it is still running. |
| `:Runs stop` | Interrupt the latest launch. |

`run`, `debug` and `show` accept everything the CLI does, with Tab completion,
as in `:Runs run My\ App --workspace`. The CLI asks before it starts anything,
exactly as in a shell. The plugin defines no mappings. See
[`:help runs`](doc/runs.txt) for suggestions and settings, and check the
installation with `:checkhealth runs`.

## Coding agents

An agent that does not know `runs` tends to rebuild a launch command from the
XML. The skill in
[`skills/ide-run-configurations`](skills/ide-run-configurations/SKILL.md)
tells it to list, inspect and start the existing configuration instead, and
how to handle servers, debugging and blocked entries. It needs `runs` on PATH.

To install it, copy the folder from a checkout of this repository into the
skills directory of your agent:

| Agent | For all your projects | For one project, shared through Git |
| --- | --- | --- |
| Claude Code | `~/.claude/skills/` | `.claude/skills/` |
| Codex | `~/.agents/skills/` | `.agents/skills/` |

```sh
mkdir -p ~/.claude/skills
cp -r skills/ide-run-configurations ~/.claude/skills/
```

For other agents, or in addition to the skill, add a line to the `AGENTS.md`
or `CLAUDE.md` of your project:

```markdown
Start this project's applications with its IntelliJ run configurations: find them with `runs list --json`, inspect one with `runs show '<id>' --json`, then start it with `runs run '<id>' --batch`.
```

`list` and `show` never run project code. `run --batch` does, without asking,
so the agent's own permission prompt is the only confirmation left. Allow
`runs run` and `runs debug` there only for projects you trust.

## Exit codes

| CLI code | Meaning |
| --- | --- |
| 0 | Success |
| 1 | General failure, including process startup, or a launch cancelled at the prompt |
| 2 | Invalid usage, including run or debug without `--batch` and without a terminal |
| 3 | Missing or ambiguous configuration |
| 4 | Unsupported or invalid configuration |
| 5 | Tool or resolution failure |

Once Java or a configured build tool starts, its normal exit status passes
through, including values that overlap CLI codes. On Unix an interrupt or
SIGTERM sent to `runs`, or closing its terminal, interrupts the immediate
child, which has three seconds to exit before it is killed. Under `nohup` a
launch survives its terminal. On Windows Ctrl-C ends the immediate process.
Ending `runs` itself there, as Task Manager does, or with `kill -9` on Unix can
leave the child running. Descendant processes and build daemons may survive.

### Windows and command length

Native Windows commands quote wildcard arguments to preserve literal
`*` and `?` for Java. Batch wrappers run via the system `cmd.exe` with
AutoRun and delayed expansion disabled, and the launch summary shows
`cmd.exe /d /v:off /s /c` ahead of the wrapper. The adapter rejects UNC working
directories, empty arguments, quotes, control characters, trailing
backslashes and batch metacharacters such as `%`, `!`, `^`, `&`, `|`, `<`,
`>` and parentheses. This also excludes Maven's `!profile` syntax via batch.
It limits the complete batch line to 8,191 UTF-16 units and native lines to
32,767 including the terminator. Oversize commands fail explicitly.
There is no argument-file fallback.

## Verification and limits

```sh
make                      # build ./runs
make install              # go install into GOBIN or GOPATH/bin
make install-local        # build and copy to ~/.local/bin
make uninstall-local      # remove that copy
make fmt                  # format the Go sources
make check                # formatting, go vet and the ordinary tests
make race                 # ordinary tests with the race detector
make terminal             # picker and Tab completion in a real terminal
make nvim                 # the Neovim plugin with real keystrokes
make integration-offline  # Gradle launch with local tools only
make integration          # every build tool, downloads dependencies
make release              # archives and checksums in dist/
```

`make install-local` works on Linux and macOS without root. It tells you if the
directory is not on PATH and leaves your shell startup files alone. Use
`PREFIX` to install into another `bin` directory, as in
`make install-local PREFIX="$HOME/tools"`, and pass the same value to
`make uninstall-local`.

The [Makefile](Makefile) only names plain `go`, file and script commands, so
make is optional. On Windows, run `go build ./cmd/runs`, `go vet ./...` and
`go test ./...` directly. `runs --version` prints the version Go derives from
the Git tag or commit, with `+dirty` for uncommitted changes. It prints
`(devel)` when Go supplies no version, as in a source copy without Git metadata.

The terminal test uses Python 3 and a Unix pseudo-terminal. It sends real
keystrokes to the picker, resizes the terminal and checks filtering, toggles,
cancellation, screen restoration, `TERM=dumb`, the launch prompt and child
stdin, including line mode for the child. It also drives Tab completion in Bash and Zsh and skips a shell that
is not installed.

The Neovim test needs Neovim 0.11 or newer. It sends keystrokes to a second
Neovim that runs the plugin and the built CLI against a recording wrapper.
With `RUNS_GRADLE_TEST=1` it also debugs a JVM started through Gradle and checks
that none is left behind. A stand-in replaces nvim-dap, so no test covers its
Java adapter. On Windows, run `nvim -l scripts/test-nvim.lua runs.exe` directly.

The offline opt-in test builds the CLI, copies fresh sources into a directory with
spaces, and uses a recording `gradlew` script that delegates to real
`gradle --offline`. It checks output, wrapper use, the launcher override,
disabled Make, JPMS rejection and exit 42. The ordinary suite includes
recording scripts for passive commands, declined prompts and batch launches.

The network suite requires JDK 21 and Gradle and Maven on PATH. It downloads
plugins, dependencies and wrapper distributions in the course of testing.
It checks Kotlin, multi-project classpath order, toolchains, Spring Boot,
JUnit class, method and inherited-method selection, a `jdb` debugger attach
and generated Gradle 9.2.1 and Maven 3.10.2 wrappers against direct commands.
The [CI workflow](.github/workflows/ci.yml) runs unit, Neovim and integration jobs.
For a version tag it then publishes the archives as a GitHub release.
On Linux, the release script requires Bash, Go, tar, zip, unzip, cmp
and sha256sum.
It writes archives and verified SHA-256 checksums under `dist/` for Linux
and macOS on amd64 and arm64, plus Windows amd64.

JVM launches target conventional, non-modular Gradle projects. Applications
use the `main` source set and JUnit uses `test`. JPMS, composite builds, custom
IntelliJ classpaths, other source sets, compound configurations, other plugin
types and Maven-backed JVM classpath resolution are unsupported. The arm64
archives are cross-compiled only.

Nonempty Gradle [WAR provided dependencies](https://docs.gradle.org/current/userguide/war_plugin.html)
block JVM launches with either provided-scope setting. They can already be on
the runtime classpath, and removing them safely requires more information
about the IDE's dependency scopes.

## Legal

This is a private hobby project. It is in no way or form affiliated with
or endorsed by JetBrains, The Eclipse Foundation, Microsoft or any other
tool vendor.

AI was used to produce this code. It can contain fatal errors.
Be cautious and don't use it with critical or production-level projects.

## License

[MIT](LICENSE). The executables contain code under the
[licenses of other projects](THIRD_PARTY_LICENSES).
