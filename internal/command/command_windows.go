package command

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"unicode/utf16"

	"runs/internal/model"
)

func prepare(ctx context.Context, exe string, args []string, dir string) (*exec.Cmd, *model.Diagnostic) {
	switch strings.ToLower(filepath.Ext(exe)) {
	case ".cmd", ".bat":
		line, d := batchLine(exe, args, dir)
		if d != nil {
			return nil, d
		}
		root := os.Getenv("SystemRoot")
		if !filepath.IsAbs(root) {
			d := model.Error("E_TOOL_NOT_FOUND", "Cannot locate Windows command interpreter.", "Set SystemRoot to the Windows directory.")
			return nil, &d
		}
		cmd := exec.CommandContext(ctx, filepath.Join(root, "System32", "cmd.exe"))
		cmd.SysProcAttr = &syscall.SysProcAttr{CmdLine: line}
		return cmd, nil
	case ".exe", ".com":
		size := 0
		for _, word := range append([]string{exe}, args...) {
			size += len(utf16.Encode([]rune(syscall.EscapeArg(word)))) + 1
			if size > 32767 {
				return nil, tooLong()
			}
		}
		return exec.CommandContext(ctx, exe, args...), nil
	default:
		d := model.Error("E_WRAPPER_UNUSABLE", "Unrecognized Windows executable format.", "Use a native executable or a .bat or .cmd wrapper.")
		return nil, &d
	}
}
