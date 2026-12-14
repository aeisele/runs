package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsWrapperTrustAndArguments(t *testing.T) {
	root := filepath.Join(t.TempDir(), "project with spaces")
	if err := os.MkdirAll(filepath.Join(root, ".run"), 0755); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("../../testdata/gradle-tasks/.run/Record.run.xml")
	if err != nil {
		t.Fatal(err)
	}
	write := func(name, content string) {
		if err := os.WriteFile(filepath.Join(root, name), []byte(content), 0644); err != nil {
			t.Fatal(err)
		}
	}
	const file = ".run/Record.run.xml"
	write(file, string(data))
	write("gradlew.bat", "@echo off\r\necho invoked>marker\r\necho [%~1][%~2][%~3][%~4]\r\nexit /b 42\r\n")
	for _, args := range [][]string{{"list"}, {"doctor"}, {"show", "Record"}, {"plan", "Record"}} {
		jsonCommand(t, 0, append(args, "--root", root)...)
	}
	invoke(t, 6, "run", "Record", "--root", root)
	write(file, strings.Replace(string(data), "two words", "%PATH%", 1))
	invoke(t, 4, "run", "Record", "--root", root, "--trust")
	if _, err := os.Stat(filepath.Join(root, "marker")); !os.IsNotExist(err) {
		t.Fatal("executed passive or unsafe command")
	}
	write(file, string(data))
	out, _ := invoke(t, 42, "run", "Record", "--root", root, "--trust")
	if strings.TrimSpace(out) != "[clean][record][--quiet][-Pmessage=two words]" {
		t.Fatal(out)
	}
}
