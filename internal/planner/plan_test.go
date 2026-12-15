package planner

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"runs/internal/model"
)

func TestWrapperPrecedence(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX execute permissions")
	}
	root := t.TempDir()
	bin := t.TempDir()
	installed := filepath.Join(bin, "gradle")
	wrapper := filepath.Join(root, "gradlew")
	t.Setenv("PATH", bin)
	test := func(want, code string) {
		t.Helper()
		got, d := Inspect(root).Gradle.selectTool("Gradle")
		if got != want || (d == nil) != (code == "") || d != nil && d.Code != code {
			t.Fatalf("got %q %+v, want %q %q", got, d, want, code)
		}
	}
	test("", "E_TOOL_NOT_FOUND")
	if err := os.WriteFile(installed, nil, 0755); err != nil {
		t.Fatal(err)
	}
	test(installed, "")
	if err := os.WriteFile(wrapper, nil, 0644); err != nil {
		t.Fatal(err)
	}
	test("", "E_WRAPPER_UNUSABLE")
	if err := os.Chmod(wrapper, 0755); err != nil {
		t.Fatal(err)
	}
	test(wrapper, "")
	if err := os.Remove(wrapper); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("missing", wrapper); err != nil {
		t.Fatal(err)
	}
	test("", "E_WRAPPER_UNUSABLE")
}

func TestPlanOverrides(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "bin"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(javaBin(root), nil, 0755); err != nil {
		t.Fatal(err)
	}
	app := model.Application{WorkingDir: root, MainClass: "Main", JDK: model.JDK{Source: "configuration", Home: "IDE SDK name"}}
	spec := model.RunSpec{Summary: model.Summary{ID: "example", Status: model.Deferred}, Application: &app, ProjectRoot: root}
	tools := Tools{GradleProject: true, Gradle: Tool{Installed: filepath.Join(root, "gradle.exe")}}
	p := New(spec, tools, Overrides{})
	if !p.Blocked || p.ExitCode != 5 || p.Diagnostics[0].Code != "E_JDK_UNRESOLVED" {
		t.Fatalf("silently replaced JDK: %+v", p)
	}
	for _, build := range []bool{false, true} {
		app.Build = build
		p = New(spec, tools, Overrides{JavaHome: root, Module: ":server", Extra: []string{"--json"}})
		if p.Blocked || !p.RequiresTrust || p.ProjectPath != ":server" || p.Java != javaBin(root) || p.App.JDK.Source != "override" || len(p.App.ProgramArgs) != 1 ||
			(p.Steps[1].Kind == "build_and_resolve_runtime") != build || p.Steps[2].Classpath != "deferred" {
			t.Fatal(p)
		}
		if app.JDK.Source != "configuration" || len(app.ProgramArgs) != 0 {
			t.Fatal("mutated input")
		}
	}
}

func TestIgnoreUnsupported(t *testing.T) {
	root := t.TempDir()
	app := model.Application{WorkingDir: root, MainClass: "Main", JDK: model.JDK{Deferred: true}}
	skip := model.Error("E_UNSUPPORTED_FIELD", "This setting is not supported.", model.IgnoreHint)
	skip.Ignorable = true
	spec := model.RunSpec{Summary: model.Summary{ID: "example", Status: model.Unsupported, Diagnostics: []model.Diagnostic{skip}}, Application: &app, ProjectRoot: root}
	tools := Tools{GradleProject: true, Gradle: Tool{Installed: filepath.Join(root, "gradle.exe")}}
	if p := New(spec, tools, Overrides{}); !p.Blocked || p.ExitCode != 4 || p.Status != model.Unsupported {
		t.Fatalf("launched without the flag: %+v", p)
	}
	p := New(spec, tools, Overrides{IgnoreUnsupported: true})
	if p.Blocked || p.Status != model.Deferred || !p.IgnoreUnsupported || len(p.Steps) != 3 ||
		p.Diagnostics[0].Severity != "warning" || spec.Diagnostics[0].Severity != "error" {
		t.Fatalf("did not ignore: %+v", p)
	}
	hard := skip
	hard.Ignorable = false
	spec.Diagnostics = append(spec.Diagnostics, hard)
	if p := New(spec, tools, Overrides{IgnoreUnsupported: true}); !p.Blocked || p.Diagnostics[0].Severity != "error" {
		t.Fatalf("ignored a hard blocker: %+v", p)
	}
}
