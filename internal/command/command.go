// Package command prepares native argv or a restricted Windows batch invocation.
// Preparing or validating a command never starts a process.
package command

import (
	"context"
	"os/exec"
	"strings"
	"time"
	"unicode"
	"unicode/utf16"

	"github.com/aeisele/runs/internal/model"
)

func New(ctx context.Context, exe string, args []string, dir string) (*exec.Cmd, *model.Diagnostic) {
	cmd, d := prepare(ctx, exe, args, dir)
	if d != nil {
		return nil, d
	}
	cmd.Dir = dir
	cmd.WaitDelay = 3 * time.Second
	return cmd, nil
}

// batchFlags disable AutoRun commands and delayed expansion.
var batchFlags = []string{"/d", "/v:off", "/s", "/c"}

// cmd.exe /s strips the outer pair of quotes. Keep the executable and
// every argument individually quoted inside that pair. Reject characters
// interpreted during expansion, reparsing or forwarding via %*.
func batchLine(exe string, args []string, dir string) (string, *model.Diagnostic) {
	var line strings.Builder
	line.WriteString("cmd.exe " + strings.Join(batchFlags, " ") + ` "`)
	for i, word := range append([]string{exe}, args...) {
		if strings.HasPrefix(dir, `\\`) || word == "" || strings.ContainsAny(word, `"%!^&|<>()`) || strings.ContainsFunc(word, unicode.IsControl) || strings.HasSuffix(word, `\`) {
			d := model.Error("E_UNSUPPORTED_WRAPPER_ARGUMENT", "Cannot safely pass this directory or argument through a Windows batch file.", "Use a local path, nonempty arguments and no shell metacharacters, quotes or trailing backslashes.")
			return "", &d
		}
		if i != 0 {
			line.WriteByte(' ')
		}
		line.WriteByte('"')
		line.WriteString(word)
		line.WriteByte('"')
	}
	line.WriteByte('"')
	if len(utf16.Encode([]rune(line.String()))) > 8191 {
		return "", tooLong()
	}
	return line.String(), nil
}

func tooLong() *model.Diagnostic {
	d := model.Error("E_COMMAND_TOO_LONG", "The command exceeds the Windows command-line limit.", "Shorten the classpath, arguments or project path.")
	return &d
}
