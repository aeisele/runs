package command

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"github.com/aeisele/runs/internal/model"
)

func interpreter() (string, bool) {
	root := os.Getenv("SystemRoot")
	return filepath.Join(root, "System32", "cmd.exe"), filepath.IsAbs(root)
}

// Interpreter returns the program and options that start exe ahead of
// it: cmd.exe for a batch wrapper, otherwise nothing.
func Interpreter(exe string) []string {
	switch strings.ToLower(filepath.Ext(exe)) {
	case ".cmd", ".bat":
		shell, _ := interpreter()
		return append([]string{shell}, batchFlags...)
	}
	return nil
}

func prepare(ctx context.Context, exe string, args []string, dir string) (*exec.Cmd, *model.Diagnostic) {
	switch strings.ToLower(filepath.Ext(exe)) {
	case ".cmd", ".bat":
		line, d := batchLine(exe, args, dir)
		if d != nil {
			return nil, d
		}
		shell, ok := interpreter()
		if !ok {
			d := model.Error("E_TOOL_NOT_FOUND", "Cannot locate Windows command interpreter.", "Set SystemRoot to the Windows directory.")
			return nil, &d
		}
		cmd := exec.CommandContext(ctx, shell)
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
		return cmd, nil
	case ".exe", ".com":
		cmd := exec.CommandContext(ctx, exe, args...)
		var line strings.Builder
		size := 0
		for i, word := range cmd.Args {
			escaped := syscall.EscapeArg(word)
			// java.exe expands unquoted wildcards in program arguments,
			// even without a shell. EscapeArg quotes whitespace only.
			if strings.ContainsAny(word, "*?") && !strings.HasPrefix(escaped, `"`) {
				trailing := len(word) - len(strings.TrimRight(word, `\`))
				escaped = `"` + escaped + strings.Repeat(`\`, trailing) + `"`
			}
			size += len(utf16.Encode([]rune(escaped))) + 1
			if size > 32767 {
				return nil, tooLong()
			}
			if i != 0 {
				line.WriteByte(' ')
			}
			line.WriteString(escaped)
		}
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line.String()}
		return cmd, nil
	default:
		d := model.Error("E_WRAPPER_UNUSABLE", "Unrecognized Windows executable format.", "Use a native executable or a .bat or .cmd wrapper.")
		return nil, &d
	}
}
