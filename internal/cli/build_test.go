package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestBuildTrustAndStreams(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX recording scripts")
	}
	for _, tc := range []struct{ name, source, wrapper, want string }{
		{"Record", "gradle-tasks/.run/Record.run.xml", "gradlew", "clean\nrecord\n--quiet\n-Pmessage=two words\n"},
		{"Resources", "maven/.idea/runConfigurations/Resources.xml", "mvnw", "-Dmessage=two words\n-B\n-q\n-f\npom.xml\n-Pdemo\nvalidate\nprocess-resources\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.MkdirAll(filepath.Join(root, ".run"), 0755); err != nil {
				t.Fatal(err)
			}
			dir := filepath.Join(root, "sub project")
			if err := os.Mkdir(dir, 0755); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join("..", "..", "testdata", tc.source))
			if err != nil {
				t.Fatal(err)
			}
			xml := strings.Replace(string(data), "$PROJECT_DIR$", "$PROJECT_DIR$/sub project", 1)
			if err := os.WriteFile(filepath.Join(root, ".run/task.run.xml"), []byte(xml), 0644); err != nil {
				t.Fatal(err)
			}
			write := func(dir, body string, mode os.FileMode) {
				if err := os.WriteFile(filepath.Join(dir, tc.wrapper), []byte("#!/bin/sh\n"+body), mode); err != nil {
					t.Fatal(err)
				}
			}
			write(root, "echo parent > \"$MARKER\"\nexit 31", 0755)
			marker := filepath.Join(root, "marker")
			t.Setenv("MARKER", marker)
			t.Setenv("BUILD_MODE", "parent")
			for _, cmd := range []string{"show", "plan"} {
				doc := jsonCommand(t, 0, cmd, tc.name, "--root", root)
				if strings.Contains(doc, "configured") || !strings.Contains(doc, "redacted") {
					t.Fatalf("redaction failed: %s", doc)
				}
			}
			run := []string{"run", tc.name, "--root", root}
			invoke(t, 6, run...)
			for _, args := range [][]string{{"--trust", "--", "extra"}, {"--trust", "--java-home", root}, {"--trust", "--module", ":"}} {
				invoke(t, 2, append(run, args...)...)
			}
			write(dir, "exit 0", 0644)
			invoke(t, 5, append(run, "--trust")...)
			if _, err := os.Stat(marker); !os.IsNotExist(err) {
				t.Fatal("invoked blocked wrapper")
			}
			if err := os.Chmod(filepath.Join(dir, tc.wrapper), 0755); err != nil {
				t.Fatal(err)
			}
			write(dir, `echo "$BUILD_MODE" > marker
printf '%s\n' "$@"
echo child >&2
exit 42`, 0755)
			out, stderr := invoke(t, 42, append(run, "--trust")...)
			got, err := os.ReadFile(filepath.Join(dir, "marker"))
			if err != nil || string(got) != "configured\n" || out != tc.want || !strings.Contains(stderr, "child") {
				t.Fatalf("execution: %v %q %q %q", err, got, out, stderr)
			}
		})
	}
}
