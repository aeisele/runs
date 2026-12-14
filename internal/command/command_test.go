package command

import (
	"strings"
	"testing"
)

func TestBatchQuoting(t *testing.T) {
	path := `C:\project ü\gradlew.bat`
	args := []string{":app:run", "-Pkey=two words", `C:\path with spaces\file`}
	line, d := batchLine(path, args, `C:\project ü`)
	if d != nil || line != `cmd.exe /d /v:off /s /c ""C:\project ü\gradlew.bat" ":app:run" "-Pkey=two words" "C:\path with spaces\file""` {
		t.Fatal(line, d)
	}
	for _, bad := range []string{"", "%VAR%", "!x!", "a^b", "x|echo", "&", "<", ">", "(", "\r", "\n", "\"", "trailing\\", "a\x00b"} {
		if _, d := batchLine(path, []string{bad}, ""); d == nil {
			t.Errorf("accepted %q", bad)
		}
	}
	if _, d := batchLine(path, args, `\\server\share`); d == nil {
		t.Fatal("accepted UNC working directory")
	}
	if _, d := batchLine(`C:\a&b\mvnw.cmd`, args, ""); d == nil {
		t.Fatal("accepted shell syntax in path")
	}
	if _, d := batchLine(path, []string{strings.Repeat("😀", 4100)}, ""); d == nil || d.Code != "E_COMMAND_TOO_LONG" {
		t.Fatal(d)
	}
}
