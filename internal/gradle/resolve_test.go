package gradle

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestMapping(t *testing.T) {
	dir := t.TempDir()
	projects := []project{
		{":", "root.with.dots", dir, []string{"main", "test"}},
		{":tools", "tools", dir, nil},
		{":tools:app", "app", dir, []string{"main"}},
		{":services:app", "app", dir, []string{"main"}},
		{":app.main", "app.main", dir, []string{"main"}},
	}
	for _, tc := range []struct {
		module, override, want, code string
	}{
		{"root.with.dots.main", "", ":", ""},
		{"root.with.dots", "", ":", ""},
		{"root.with.dots.tools.app.main", "", ":tools:app", ""},
		{"", "", "", "E_MODULE_AMBIGUOUS"},
		{"app.main", "", "", "E_MODULE_AMBIGUOUS"},
		{"app", "", "", "E_MODULE_AMBIGUOUS"},
		{"app.main", ":services:app", ":services:app", ""},
		{"app", ":", ":", ""},
		{"app", ":tools", "", "E_MODULE_NOT_FOUND"},
		{"root.with.dots.test", "", "", "E_UNSUPPORTED_SOURCE_SET"},
		{"unknown", "", "", "E_MODULE_NOT_FOUND"},
		{"root.with.dots", ":missing", "", "E_MODULE_NOT_FOUND"},
	} {
		got, problem := selectProject(projects, tc.module, tc.override, "main")
		if got != tc.want || (problem == nil) != (tc.code == "") || (problem != nil && problem.Code != tc.code) {
			t.Errorf("%+v => %q %+v", tc, got, problem)
		}
		if tc.code == "E_MODULE_AMBIGUOUS" && tc.module == "app.main" && (problem == nil || !slices.Equal(problem.Candidates, []string{":app.main", ":services:app", ":tools:app"})) {
			t.Errorf("missing candidates: %+v", problem)
		}
	}
	if got, d := selectProject(projects[:1], "", "", "main"); got != ":" || d != nil {
		t.Fatalf("singleton: %s %+v", got, d)
	}
	if _, d := selectProject(projects[:1], "unknown", "", "main"); d == nil {
		t.Fatal("guessed an unmatched module")
	}
	if _, d := selectProject(nil, "", "", "main"); d == nil || d.Code != "E_GRADLE_PROBE_FAILED" {
		t.Fatal("accepted malformed graph")
	}
	collision := project{":other", "root.with.dots.test", dir, []string{"main"}}
	if _, d := selectProject(append(projects, collision), collision.Name, "", "main"); d == nil || d.Code != "E_MODULE_AMBIGUOUS" {
		t.Fatal("guessed a project for an ambiguous test source set")
	}
}

func TestRuntimeValidation(t *testing.T) {
	java, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	paths := []string{filepath.Join(dir, "z classes"), filepath.Join(dir, "a.jar")}
	rt, d := validate(response{Java: java, Classpath: paths})
	if d != nil || rt.Classpath != strings.Join(paths, string(filepath.ListSeparator)) {
		t.Errorf("order changed: %+v, %+v", rt, d)
	}
	for _, cp := range [][]string{nil, {""}, {"relative"}, {dir + string(filepath.ListSeparator) + dir}, {filepath.Join(dir, "*")}} {
		if _, d := validate(response{Java: java, Classpath: cp}); d == nil || d.Code != "E_CLASSPATH_UNRESOLVED" {
			t.Errorf("accepted %v", cp)
		}
	}
	if _, d := validate(response{Java: dir, Classpath: paths}); d == nil || d.Code != "E_JDK_UNRESOLVED" {
		t.Fatal("accepted invalid launcher")
	}
}

func TestTestSourceSetMapping(t *testing.T) {
	dir := t.TempDir()
	projects := []project{{":", "demo", dir, []string{"main"}}, {":app", "app", dir, []string{"main", "test"}}}
	for _, module := range []string{"", "app", "demo.app.test", "app.test"} {
		if path, d := selectProject(projects, module, "", "test"); path != ":app" || d != nil {
			t.Fatal(module, path, d)
		}
	}
	for _, module := range []string{"demo", "app.main", "other"} {
		if _, d := selectProject(projects, module, "", "test"); d == nil {
			t.Fatal(module)
		}
	}
	if _, d := selectProject(projects, "", ":", "test"); d == nil {
		t.Fatal("accepted project without test set")
	}
}
