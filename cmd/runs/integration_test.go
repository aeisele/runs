package main

import (
	"bytes"
	"context"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/command"
)

// These test projects resolve pinned plugins and artifacts. Integration runs
// use fresh copies so an earlier developer build cannot satisfy a test.
type fixture struct {
	root, binary string
}

func integration(t *testing.T, name string) fixture {
	t.Helper()
	if os.Getenv("RUNS_INTEGRATION") != "1" {
		t.Skip("set RUNS_INTEGRATION=1 to run real build-tool tests with dependency downloads")
	}
	tmp, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f := fixture{filepath.Join(tmp, "project ü with spaces"), filepath.Join(tmp, "runs.exe")}
	if out, err := exec.Command("go", "build", "-o", f.binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	source := os.DirFS(filepath.Join("..", "..", "testdata", name))
	err = fs.WalkDir(source, ".", func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		dest := filepath.Join(f.root, filepath.FromSlash(path))
		if d.IsDir() {
			switch d.Name() {
			case ".gradle", ".kotlin", "build", "target":
				return fs.SkipDir
			}
			return os.MkdirAll(dest, 0755)
		}
		data, err := fs.ReadFile(source, path)
		if err != nil {
			return err
		}
		return os.WriteFile(dest, data, 0644)
	})
	if err != nil {
		t.Fatal(err)
	}
	return f
}

func (f fixture) write(t *testing.T, path, data string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(f.root, path), []byte(data), 0755); err != nil {
		t.Fatal(err)
	}
}

func (f fixture) cli(t *testing.T, code int, args ...string) (string, string) {
	t.Helper()
	cmd := exec.Command(f.binary, args...)
	cmd.Dir = f.root
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if cmd.ProcessState == nil || cmd.ProcessState.ExitCode() != code {
		t.Fatalf("%v: %v, want exit %d\n%s\n%s", args, err, code, stdout.String(), stderr.String())
	}
	return strings.ReplaceAll(stdout.String(), "\r\n", "\n"), stderr.String()
}

func TestKotlin(t *testing.T) {
	f := integration(t, "gradle-kotlin")
	out, _ := f.cli(t, 0, "run", "Greeting", "--batch")
	if out != "Kotlin hello world on Java 21\n" {
		t.Fatal(out)
	}
}

func TestMultiProject(t *testing.T) {
	f := integration(t, "gradle-multi")
	_, stderr := f.cli(t, 5, "run", "Ambiguous", "--batch")
	if !strings.Contains(stderr, "E_MODULE_AMBIGUOUS") || !strings.Contains(stderr, ":app, :other:app") {
		t.Fatal(stderr)
	}
	jar := filepath.Join(f.root, "lib", "build", "libs", "lib.jar")
	if _, err := os.Stat(jar); !os.IsNotExist(err) {
		t.Fatal("built before module selection")
	}
	for _, args := range [][]string{{"Multi"}, {"Ambiguous", "--module", ":app"}} {
		out, _ := f.cli(t, 0, append([]string{"run", "--batch"}, args...)...)
		if out != "dependency=passed\napp resource\nlibrary resource\njava=21\n" {
			t.Fatalf("runtime classpath: %q", out)
		}
		if _, err := os.Stat(jar); err != nil {
			t.Fatalf("dependency artifact: %v", err)
		}
	}
	f.write(t, "app/build.gradle", "java.toolchain.languageVersion = JavaLanguageVersion.of(99)\n")
	_, stderr = f.cli(t, 5, "run", "Multi", "--batch")
	if !strings.Contains(stderr, "E_GRADLE_PROBE_FAILED") || !strings.Contains(stderr, "99") {
		t.Fatal(stderr)
	}
}

func TestSpringBoot(t *testing.T) {
	f := integration(t, "gradle-spring")
	for _, tc := range []struct{ name, want string }{
		{"Profiles", "profiles=dev,local\nresource=local\nvalue=from XML\ncli=argument\njmx=false\noptimized=false\n"},
		{"Defaults", "profiles=\nresource=base\nvalue=base\ncli=base\njmx=false\noptimized=false\n"},
	} {
		out, _ := f.cli(t, 0, "run", tc.name, "--batch")
		if !strings.HasSuffix(out, tc.want) {
			t.Fatalf("Spring Environment for %s: %q", tc.name, out)
		}
	}
	// IntelliJ adds compile-only dependencies such as Lombok by default.
	// Their position is unknown, so only an explicit request drops them.
	build, err := os.ReadFile(filepath.Join(f.root, "build.gradle"))
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, "build.gradle", string(build)+"dependencies { compileOnly 'org.projectlombok:lombok:1.18.36' }\n")
	_, stderr := f.cli(t, 4, "run", "Defaults", "--batch")
	if !strings.Contains(stderr, "E_UNSUPPORTED_PROVIDED_SCOPE") || !strings.Contains(stderr, "--ignore-unsupported") {
		t.Fatal(stderr)
	}
	out, stderr := f.cli(t, 0, "run", "Defaults", "--batch", "--ignore-unsupported")
	if !strings.HasSuffix(out, "profiles=\nresource=base\nvalue=base\ncli=base\njmx=false\noptimized=false\n") || !strings.Contains(stderr, "Ignoring [INCLUDE_PROVIDED_SCOPE]") {
		t.Fatal(out, stderr)
	}
	// A WAR puts providedRuntime on the Gradle runtime classpath even
	// when the IntelliJ configuration explicitly excludes provided scope.
	f.write(t, "build.gradle", "plugins { id 'war' }\ndependencies { providedRuntime files('provided.jar') }\n")
	_, stderr = f.cli(t, 4, "run", "Profiles", "--batch")
	if !strings.Contains(stderr, "E_UNSUPPORTED_PROVIDED_SCOPE") || !strings.Contains(stderr, "providedRuntime") {
		t.Fatal(stderr)
	}
}

func TestBuildWrappers(t *testing.T) {
	for _, tc := range []struct {
		name, config, marker, want string
		bootstrap, direct          []string
	}{
		{"gradle-tasks", "Record", "build/observed.txt", "two words/configured",
			[]string{"gradle", "-q", "wrapper", "--gradle-version", "9.2.1", "--no-validate-url"},
			[]string{"gradlew", "clean", "record", "--quiet", "-Pmessage=two words"}},
		{"maven", "Resources", "target/classes/observed.txt", "profile/two words/configured",
			[]string{"mvn", "-B", "-q", "-N", "org.apache.maven.plugins:maven-wrapper-plugin:3.3.4:wrapper", "-Dmaven=3.10.2"},
			[]string{"mvnw", "-Dmessage=two words", "-B", "-q", "-f", "pom.xml", "-Pdemo", "validate", "process-resources"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := integration(t, tc.name)
			exe, err := exec.LookPath(tc.bootstrap[0])
			if err != nil {
				t.Fatal(err)
			}
			cmd, d := command.New(context.Background(), exe, tc.bootstrap[1:], f.root)
			if d != nil {
				t.Fatal(d)
			}
			if data, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("generate wrapper: %v\n%s", err, data)
			}
			t.Setenv("BUILD_MODE", "parent")
			wrapper := tc.direct[0]
			if runtime.GOOS == "windows" {
				wrapper += map[string]string{"gradlew": ".bat", "mvnw": ".cmd"}[wrapper]
			}
			_, stderr := f.cli(t, 0, "run", tc.config, "--batch")
			// The project path contains spaces, so the summary quotes it.
			display := tc.direct[1]
			if strings.Contains(display, " ") {
				display = "'" + display + "'"
			}
			if !strings.Contains(stderr, "The repository wrapper may download") || !strings.Contains(stderr, wrapper+"' "+display) {
				t.Fatal("did not select wrapper", stderr)
			}
			marker := filepath.Join(f.root, tc.marker)
			data, err := os.ReadFile(marker)
			if err != nil || strings.TrimSpace(string(data)) != tc.want {
				t.Fatalf("observed %q (%v), want %q", data, err, tc.want)
			}
			// Compare with a separately specified wrapper command. Require
			// it to regenerate the output, even on an incremental build.
			if err := os.Remove(marker); err != nil {
				t.Fatal(err)
			}
			t.Setenv("BUILD_MODE", "configured")
			direct, d := command.New(context.Background(), filepath.Join(f.root, wrapper), tc.direct[1:], f.root)
			if d != nil {
				t.Fatal(d)
			}
			if out, err := direct.CombinedOutput(); err != nil {
				t.Fatalf("direct wrapper invocation: %v\n%s", err, out)
			}
			manual, err := os.ReadFile(marker)
			if err != nil || !bytes.Equal(manual, data) {
				t.Fatalf("direct wrapper produced %q (%v), runs produced %q", manual, err, data)
			}
		})
	}
}
