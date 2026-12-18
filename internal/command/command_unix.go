//go:build !windows

package command

import (
	"context"
	"os"
	"os/exec"

	"github.com/aeisele/runs/internal/model"
)

// Interpreter returns the program that starts exe ahead of it. Unix runs
// executables and scripts directly.
func Interpreter(string) []string { return nil }

func prepare(ctx context.Context, exe string, args []string, _ string) (*exec.Cmd, *model.Diagnostic) {
	cmd := exec.CommandContext(ctx, exe, args...)
	// Forward a direct interrupt to the foreground child. WaitDelay
	// limits how long an unresponsive process can hold up cancellation.
	cmd.Cancel = func() error { return cmd.Process.Signal(os.Interrupt) }
	return cmd, nil
}
