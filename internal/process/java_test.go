package process

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/gradle"
	"github.com/aeisele/runs/internal/model"
)

func TestEnvironment(t *testing.T) {
	parent := []string{"Path=first", "A=before", "B=unchanged=value"}
	overlay := model.Environment{"PATH": "second", "A": ""}
	if got := environment(parent, overlay, false); !slices.Equal(got, []string{"A=", "B=unchanged=value", "PATH=second", "Path=first"}) {
		t.Fatal(got)
	}
	if got := environment(parent, overlay, true); !slices.Equal(got, []string{"A=", "B=unchanged=value", "PATH=second"}) {
		t.Fatal(got)
	}
	if got := environment(nil, nil, false); got == nil || len(got) != 0 {
		t.Fatal("empty environment must not inherit")
	}
}

func TestLaunchStreamsAndIsolation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses a POSIX stand-in for Java")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "java")
	if err := os.WriteFile(file, []byte(`#!/bin/sh
read -r line
printf '%s\n' "$line" "$PARENT" "$APP_ENV" "$@"
echo child >&2
exit 6
`), 0755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PARENT", "inherited")
	for _, inherit := range []bool{false, true} {
		app := model.Application{WorkingDir: dir, VMArgs: []string{"-Dkey=two words"}, MainClass: "Main", ProgramArgs: []string{"", "$(date)", "*"}, InheritEnv: inherit, Env: model.Environment{"APP_ENV": "configured"}}
		var stdout, stderr bytes.Buffer
		code, d := Launch(context.Background(), gradle.Runtime{Java: file, Classpath: "path with spaces"}, app, strings.NewReader("input\n"), &stdout, &stderr)
		want := "input\n\nconfigured\n-Dkey=two words\n-cp\npath with spaces\nMain\n\n$(date)\n*\n"
		if inherit {
			want = strings.Replace(want, "\n\n", "\ninherited\n", 1)
		}
		if code != 6 || d != nil || stderr.String() != "child\n" || stdout.String() != want {
			t.Fatalf("%d: %+v, %q %q", code, d, stdout.String(), stderr.String())
		}
	}
}
