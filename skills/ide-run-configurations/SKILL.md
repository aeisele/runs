---
name: ide-run-configurations
description: List, inspect, run and debug a project's existing IntelliJ run configurations from the shell with the `runs` CLI, without the IDE. Use when the user names a run configuration or asks to start, run or debug the app or a test the way IntelliJ does, or when you need to start an application in a project with .run/*.run.xml or .idea/runConfigurations/*.xml. Not for plain Gradle or Maven builds and test suites without a run configuration.
---

# IDE run configurations

A shared IntelliJ run configuration already records the main class, arguments,
profiles, environment, working directory and JDK of a launch. The `runs` CLI
starts it as configured. Use it instead of rebuilding a `java`, `gradle` or
`mvn` command from the XML.

If `runs` is not on PATH, tell the user and offer
`go install github.com/aeisele/runs/cmd/runs@latest`. Do not install it
without their consent.

## Workflow

1. **Find it.** `runs list --json` prints `id`, `name`, `kind` and `status` of
   each configuration. Use the full `id`, such as
   `intellij:.run/Example.run.xml#0`, in the next steps and quote it. Numbers
   can change and names can be ambiguous.
2. **Inspect it.** `runs show '<id>' --json` runs no project code. Read
   `launch.steps` for what will start. If `launch.blocked` is true, the reasons
   are in `diagnostics` and `launch.diagnostics`. The exit code is 0 either way.
3. **Run it.** `runs run '<id>' --batch`. Without `--batch` and a terminal,
   `run` and `debug` start nothing and exit 2.

`--batch` replaces the confirmation a person would give, so always do step 2
first. A launch runs the project's build scripts and application with the
user's permissions. If the steps point at something the user may not expect,
such as a production profile or a migration, ask before launching.

`runs run --help` describes flags such as `--module` and `--java-home`.
Application arguments go last, after `--`, as in
`runs run '<id>' --batch -- --port 8081`. Only Application and Spring Boot
configurations accept them.

## Servers and other long launches

`runs run` stays in the foreground until the application exits. Start servers
in the background and watch their output for readiness. The launch summary,
diagnostics and Gradle's preparation output go to stderr. The application keeps
its own stdout and stderr.

On Linux and macOS, stop a launch with a plain `kill` of the `runs` process. It
gives the application three seconds to exit. `kill -9`, or ending the process
on Windows, can leave the application running and its port taken. Check that it
is gone before starting it again.

## Debugging

`runs debug '<id>' --batch` opens a JDWP port on 127.0.0.1:5005 and waits for a
debugger before running any code, so it looks stuck until one attaches. Run it
in the background, or add `--no-suspend` to start right away. `--port` changes
the port. Gradle and Maven configurations cannot be debugged this way.

## When something does not work

- **The configuration is missing.** It may be private. Add `--workspace` to
  include `.idea/workspace.xml`, and repeat the flag on every later command. In
  a nested build, point `--root` at the directory that holds the configurations.
- **It is blocked.** Report the diagnostic to the user. Do not quietly start a
  hand-built command instead, because it would not be the configured launch.
- **Its errors are marked `"ignorable": true`.** If all of them are,
  `--ignore-unsupported` launches without those settings. That changes the
  launch, so name the dropped settings and let the user decide.
- **It failed.** Once a build tool or Java has started, its exit code passes
  through and can equal one of the CLI's own. The CLI's own errors have an `E_`
  code on stderr: 2 is wrong usage, 3 a missing or ambiguous configuration,
  4 an unsupported or invalid one and 5 a missing tool or failed resolution.

Do not edit a configuration file to get past a problem unless the user asks.
`runs` redacts environment values. Do not copy them from the XML into your
output.
