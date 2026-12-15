package main

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

// This test deliberately goes through the built CLI, real Gradle, javac,
// processResources and the native JVM. It needs a local JDK 21 and Gradle.
func TestGradleLaunch(t *testing.T) {
	if os.Getenv("RUNS_GRADLE_TEST") != "1" {
		t.Skip("set RUNS_GRADLE_TEST=1 for the offline Gradle integration test")
	}
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(tmp, "runs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	project := filepath.Join(tmp, "JVM project with spaces")
	fixture := filepath.Join("..", "..", "testdata", "gradle-java")
	read := func(name string) string {
		t.Helper()
		data, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(project, name), []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	// Never reuse build outputs from a previous demo.
	for _, dir := range []string{"src", ".run", "work dir"} {
		if err := os.CopyFS(filepath.Join(project, dir), os.DirFS(filepath.Join(fixture, dir))); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"build.gradle", "settings.gradle"} {
		write(name, read(name))
	}
	if runtime.GOOS == "windows" {
		write("gradlew.bat", "@echo off\r\necho invoked>>wrapper.log\r\ngradle.bat --offline %*\r\n")
	} else {
		write("gradlew", `#!/bin/sh
echo invoked >> wrapper.log
echo "ordinary Gradle console output"
exec gradle --offline "$@"
`)
	}
	t.Setenv("APP_ENV", "parent")
	t.Setenv("TMPDIR", filepath.Join(project, "work dir"))
	run := func(code int, name string, args ...string) string {
		t.Helper()
		cmd := exec.Command(binary, append([]string{"run", name, "--trust"}, args...)...)
		cmd.Dir = filepath.Join(project, "src")
		var stdout, stderr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &stdout, &stderr
		err := cmd.Run()
		var exit *exec.ExitError
		if err != nil && !errors.As(err, &exit) {
			t.Fatal(err)
		}
		if got := cmd.ProcessState.ExitCode(); got != code {
			t.Fatalf("run %s exited %d, want %d\n%s\n%s", name, got, code, stdout.String(), stderr.String())
		}
		if code == 4 && !strings.Contains(stderr.String(), "E_UNSUPPORTED_MODULE_PATH") {
			t.Fatal(stderr.String())
		}
		return strings.ReplaceAll(stdout.String(), "\r\n", "\n")
	}
	// The first entry in discovery order is Example. Its full ID ends in
	// #0, as does Exit42's ID in a separate file.
	got := run(0, "0", "--", "extra arg", "", "*", "--trust", ".gitkee?", `a*\`, `a"b`)
	want := fmt.Sprintf(`arg[0]=<--message>
arg[1]=<hello world>
arg[2]=<>
arg[3]=<%s/data>
arg[4]=<extra arg>
arg[5]=<>
arg[6]=<*>
arg[7]=<--trust>
arg[8]=<.gitkee?>
arg[9]=<a*\>
arg[10]=<a"b>
mode=local demo
APP_ENV=development
cwd=%s
resource=from the runtime classpath
`, project, filepath.Join(project, "work dir"))
	if got != want {
		t.Fatalf("expected\n%s\ngot\n%s", want, got)
	}
	if data, err := os.ReadFile(filepath.Join(project, "wrapper.log")); err != nil || strings.ReplaceAll(string(data), "\r\n", "\n") != "invoked\ninvoked\n" {
		t.Fatalf("wrapper did not handle both probes: %q, %v", data, err)
	}
	// Record only the application launch. The Gradle process should continue
	// using its own Java selection, regardless of --java-home.
	if runtime.GOOS == "windows" {
		run(42, "Exit42", "--module", ":", "--java-home", os.Getenv("JAVA_HOME"))
	} else {
		home := filepath.Join(project, "jdk override")
		if err := os.MkdirAll(filepath.Join(home, "bin"), 0755); err != nil {
			t.Fatal(err)
		}
		write("jdk override/bin/java", "#!/bin/sh\necho launched >> launcher.log\nexec java \"$@\"\n")
		run(42, "Exit42", "--module", ":", "--java-home", home)
		if data, err := os.ReadFile(filepath.Join(project, "launcher.log")); err != nil || string(data) != "launched\n" {
			t.Fatalf("launcher override: %q, %v", data, err)
		}
	}
	// Disabled Make must use the existing outputs. Requesting classes again
	// would now fail even on an otherwise up-to-date build.
	write("build.gradle", read("build.gradle")+"\ntasks.named('classes') { doLast { throw new GradleException('unexpected build') } }\n")
	write(".run/Exit42.run.xml", strings.Replace(read(".run/Exit42.run.xml"), `enabled="true"`, `enabled="false"`, 1))
	run(42, "1")
	// Unsupported settings can be dropped on request. JVM options that keep
	// the classpath launch reach java unchanged.
	write(".run/Ignored.run.xml", strings.NewReplacer(
		`name="Example"`, `name="Ignored"`,
		`enabled="true"`, `enabled="false"`,
		`value='-Dmode="local demo"'/>`, `value='--add-opens java.base/java.lang=ALL-UNNAMED -Dmode="local demo"'/><option name="SHORTEN_COMMAND_LINE" value="ARGS_FILE"/>`,
	).Replace(read(".run/Example.run.xml")))
	if got := run(0, "Ignored", "--ignore-unsupported"); !strings.Contains(got, "mode=local demo\n") {
		t.Fatal(got)
	}
	write("src/main/java/module-info.java", "module demo {}\n")
	run(4, "Example")
}
