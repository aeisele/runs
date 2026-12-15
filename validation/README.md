# Milestone 1 validation

## Shared configurations

On 14 December 2026 the scanner found **40 configurations in 40 files**
from 40 public repositories. It could translate 13 build invocations
statically (32.5%). Another 7 JVM configurations need Gradle resolution.
In total, 20 of 40 passed XML validation without a static blocker.

| IntelliJ kind | Files | Supported | Needs resolution | Unsupported | Invalid |
| --- | ---: | ---: | ---: | ---: | ---: |
| Application | 7 | 0 | 4 | 3 | 0 |
| Spring Boot | 7 | 0 | 3 | 4 | 0 |
| Gradle | 8 | 8 | 0 | 0 | 0 |
| Maven | 8 | 5 | 0 | 2 | 1 |
| Other types | 10 | 0 | 0 | 10 | 0 |
| **Total** | **40** | **13** | **7** | **19** | **1** |

[Results by repository](results.tsv) include recognized execution settings
and each distinct blocking diagnostic with its field. Settings include
defaults and describe the parsed portion even when a configuration is
blocked. A goal list can contain only switches, which fails the explicit
goal check. The ten other types include JUnit, Android, Kotlin-specific,
compound, shell and Clojure configurations.

These are XML-level results. A project may use Maven for a JVM application,
require a missing toolchain, have an ambiguous module or fail its build.
The static pass cannot establish any of these facts.

### Reproduction

The sample uses eight files per GitHub code search group. Four groups
targeted XML under `.run` using `MAIN_CLASS_NAME`, `GradleRunConfiguration`,
`MavenRunConfiguration` or `SpringBootApplicationConfigurationType`. The
fifth targeted `ProjectRunConfigurationManager` under `.idea/runConfigurations`.
Selection used distinct repositories with readable files and identified
licenses. The type comes from the XML, even when it differs from the
search term. This targeted sample favors known types and shared files.
It cannot establish ecosystem prevalence or recall across entire repositories.

[Sources](sources.tsv) records repository, path, Git blob ID and observed
repository license. Upstream files remain under their respective licenses.
The [evaluator](../tools/corpus/main.go) requires an authenticated `gh`
on PATH and network access. From the project root on Linux, run

```sh
go run ./tools/corpus > /tmp/runs-validation.tsv
diff -u validation/results.tsv /tmp/runs-validation.tsv
```

Each blob is fetched by ID, verified against its Git hash, scanned in
its own temporary directory and removed. The report omits argument and
environment values. The evaluator never fetches a project checkout,
invokes a wrapper or runs a build. A missing blob or API error stops the
measurement so the denominator cannot silently change.

## Real project execution

Two of the 13 statically supported entries were individually reviewed
and authorized for execution. Both were Maven configurations. Each command
ran in its own disposable Ubuntu 24.04 job on JDK 21, under an unprivileged
account with a minimal environment, no repository secrets and no repository
write permissions. The jobs verified the commit and XML blob. They made
no source patches or changes to upstream repositories.

| Project and configuration | Direct command from project root | Observed outcome for both commands |
| --- | --- | --- |
| [bsommerfeld/pathetic at ac1e686](https://github.com/bsommerfeld/pathetic/tree/ac1e686bd0e0976f63f044eda0a709de7ed552a6) · `runs run 'Build Jar' --trust` | `(cd engine && ../mvnw clean package)` | [Both exited 1](https://github.com/aeisele/runs/actions/runs/49333798201) during Maven test compilation. `AdmissibleHeuristicPathQualityTest` could not resolve `OCTILE` and `MANHATTAN` on `HeuristicStrategies`. |
| [memiiso/debezium-server-iceberg at 2096eea](https://github.com/memiiso/debezium-server-iceberg/tree/2096eeac39e34aa585a8c9235b6284252dc90f92) · `runs run 'spotless:apply' --trust` | `mvn spotless:apply` | [Both exited 0](https://github.com/aeisele/runs/actions/runs/49335756034) with Maven 3.10.2. Both tracked diffs were empty. This exercised a clean checkout that needed no formatting changes. |

**One of two attempted configurations succeeded.** Both matched their
direct command's exit status and observable outcome. Eleven supported
builds and all seven deferred JVM launches remain untested on public
repositories. No overall execution rate can be inferred from these two cases.
The one-off [package comparison](https://github.com/aeisele/runs/blob/daacd2653305c0e9d752bbf5078186e28109f494/.github/workflows/compare.yml)
and [formatter comparison](https://github.com/aeisele/runs/blob/787c847e07bb8227a237f38e3a8c3cbab7921498/.github/workflows/compare.yml)
are preserved in history. Normal CI runs only project-owned fixtures.
Further third-party builds require review and explicit authorization.

## Platform and fixture evidence

[Seven CI jobs passed](https://github.com/aeisele/runs/actions/runs/49335756197)
on the validation revision. Unit tests and real integration suites ran
on Linux amd64, macOS 15 Intel and Windows amd64. Linux also ran race
checks and packaged five targets. Linux arm64 and macOS arm64 release
archives were cross-compiled. Full integration on those targets is unverified.

The [Java test](../cmd/runs/gradle_test.go) checks the real Gradle build,
runtime resource, environment, cwd, arguments, disabled build and exit 42.
The [other integration tests](../cmd/runs/integration_test.go) check Kotlin,
multi-project dependencies, resource order, Java 21 toolchains, a real
Spring Boot application with and without overrides, and both build tools.
Generated wrappers produced byte-identical result files for the CLI and
these independently specified invocations in their respective fixtures.

```sh
BUILD_MODE=configured ./gradlew clean record --quiet '-Pmessage=two words'
BUILD_MODE=configured ./mvnw '-Dmessage=two words' -B -q -f pom.xml -Pdemo validate process-resources
```

## Decision and repeat-use trial

Continue a limited IntelliJ field trial. The two public comparisons support
the translation of Maven commands, including propagation of a real build
failure. The evidence for Java, Kotlin and Spring Boot execution comes
from controlled projects. Validate those workflows in developers' actual
Gradle projects before deciding whether to expand to another IDE.

Repeat use is unmeasured. Ask consenting developers to record the kind
of configuration, day, whether they used `runs`, a direct command or their
IDE, and any blocking diagnostic code. After two weeks, compare first use
with voluntary use on later workdays and ask who converted configurations
once and stopped. Report participants and repeat users separately from
automated runs. Omit repository names, command lines and environment
values. The CLI collects no telemetry.
