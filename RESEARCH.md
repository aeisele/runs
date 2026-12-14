# runs: Research rationale

This document summarizes the preceding research and
records the design rationale for the proof of concept.

It is not a verbatim copy of the original report,
"Post-IDE Run Configurations for Java and Kotlin in 2026".

## 1. Principal finding

There is no broadly adopted, editor-independent standard
for named Java and Kotlin run configurations that
preserves the semantics of major IDE formats.

There are standards for adjacent concerns, but they
do not fully solve this problem.

## 2. Existing formats

| System | Configuration | Limitation |
|---|---|---|
| IntelliJ | .run/*.run.xml | IDE and plugin-specific |
| IntelliJ legacy | .idea/runConfigurations/*.xml | Same semantics |
| Eclipse | Shared .launch XML | Eclipse-specific |
| VS Code | launch.json and tasks.json | Adapter-specific |
| Gradle | Tasks and JavaExec | Build-tool-specific |
| Maven | Goals, plugins and profiles | Build-tool-specific |
| DAP | Debug launch/attach requests | Adapter-specific arguments |
| LSP | Language-server protocol | No universal run-profile schema |
| BSP | Build targets and execution | Not a general named-profile format |

## 3. Why existing run configurations matter

A named run configuration is more than a command.

It may encode:

- Which application to start.
- Which project module to use.
- Runtime dependencies.
- JVM options.
- Application arguments.
- Environment.
- Working directory.
- Build prerequisites.
- JDK selection.

These are valuable repository-level execution intentions.

Discarding existing configurations in favor of a new
format creates migration and maintenance costs.

## 4. Why not build another task runner?

Existing tools already solve general command orchestration:

- just
- Task
- mise tasks
- Make
- Gradle tasks

runs should differentiate itself by importing and
executing existing run intent.

It should not compete primarily on task syntax.

A later export feature may complement existing runners.

## 5. LSP, DAP and BSP

LSP standardizes language tooling rather than a universal
repository run-configuration format.

Java language-server ecosystems expose additional
commands and debugger integrations, but these are not
a universal interoperable run-profile standard.

DAP standardizes communication between a debugger
client and adapter. Launch and attach arguments remain
adapter-specific.

BSP provides build-target discovery and operations.
It is relevant to future resolution backends but does
not replace all named IDE run configurations.

Therefore, the initial CLI should not depend on these
protocols.

## 6. Build tools as execution authorities

Gradle and Maven already understand their dependency
graphs, project structure and toolchain configuration.

Reimplementing these models in Go would be expensive,
fragile and unnecessary.

runs should delegate resolution to the build tools.

The hardest technical question is whether an IDE
Application configuration can be mapped faithfully
to a build-tool runtime model.

That is why Gradle-backed Application execution is
the central proof-of-concept experiment.

## 7. Toolchain discovery

Relevant existing mechanisms:

- Gradle Wrapper
- Maven Wrapper
- Gradle Java toolchains
- Maven toolchains
- JAVA_HOME
- PATH
- SDKMAN
- asdf
- mise

These mechanisms solve different parts of tool selection.

There is no reason to create a new Java installation
manager for the proof of concept.

Prefer wrappers, explicit requirements and build-tool
toolchain APIs.

## 8. Adjacent products

JBang:
Java script, source and JAR execution.

just and Task:
General-purpose named command execution.

mise:
Tool versions, environments and tasks.

direnv:
Directory-specific environment activation with an
explicit trust model.

dap-cli:
Command-line debugging, including reuse of VS Code
launch configurations. Relevant adjacent competition.

None of these categories alone establishes that the
specific IntelliJ-to-shell interoperability gap is
fully solved.

The existence of a technical gap does not prove
commercial demand.

## 9. Product positioning

Proposed description:

runs is a shell-native CLI for discovering, inspecting
and executing existing project run configurations.

Target users:

- Terminal-first JVM developers.
- Neovim users.
- Coding agents.
- Teams sharing IDE run configurations.

Differentiators to validate:

- No new configuration format.
- No IDE dependency.
- Explicit compatibility diagnostics.
- Cross-platform execution.
- Machine-readable discovery and planning.
- Build-tool-aware JVM resolution.

## 10. Primary references

IntelliJ run configurations:
https://www.jetbrains.com/help/idea/run-debug-configuration.html

IntelliJ Application configurations:
https://www.jetbrains.com/help/idea/run-debug-configuration-java-application.html

Gradle Wrapper:
https://docs.gradle.org/current/userguide/gradle_wrapper.html

Gradle Java toolchains:
https://docs.gradle.org/current/userguide/toolchains.html

Gradle Application plugin:
https://docs.gradle.org/current/userguide/application_plugin.html

Gradle JavaExec:
https://docs.gradle.org/current/dsl/org.gradle.api.tasks.JavaExec.html

Maven Wrapper:
https://maven.apache.org/tools/wrapper/

Maven toolchains:
https://maven.apache.org/guides/mini/guide-using-toolchains.html

VS Code launch configuration:
https://code.visualstudio.com/docs/debugtest/debugging-configuration

VS Code variables:
https://code.visualstudio.com/docs/reference/variables-reference

Language Server Protocol:
https://microsoft.github.io/language-server-protocol/

Debug Adapter Protocol:
https://microsoft.github.io/debug-adapter-protocol/

Build Server Protocol:
https://build-server-protocol.github.io/

JBang:
https://www.jbang.dev/

Task:
https://taskfile.dev/

just:
https://just.systems/

mise:
https://mise.jdx.dev/

asdf:
https://asdf-vm.com/

SDKMAN:
https://sdkman.io/

direnv:
https://direnv.net/

dap-cli:
https://github.com/roblourens/dap-cli

## 11. Open questions

- What proportion of real IntelliJ configurations can
  be executed without IDE-specific project metadata?
- How reliably can IntelliJ module names map to Gradle
  projects and source sets?
- How portable is Gradle probing across versions?
- How should complex IntelliJ argument syntax be handled?
- How frequently do users need unsupported plugin types?
- Is recurring execution more valuable than one-time
  migration to an existing task runner?
- How much startup overhead is acceptable?
- Can the CLI eventually become useful beyond the JVM?

These are empirical questions for the proof of concept,
not assumptions to encode as established facts.

## 12. Conclusion

Qualified go for a narrowly scoped proof of concept.

The architecture should preserve existing run intent,
delegate build semantics and fail explicitly when
faithful execution is not possible.
