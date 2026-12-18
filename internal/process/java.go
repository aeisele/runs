// Package process executes the resolved JVM directly, preserving argv and streams.
package process

import (
	"context"
	"errors"
	"io"
	"maps"
	"os/exec"
	"runtime"
	"slices"
	"strings"
	"syscall"

	"github.com/aeisele/runs/internal/command"
	"github.com/aeisele/runs/internal/gradle"
	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

func environment(parent []string, overrides model.Environment, windows bool) []string {
	key := func(k string) string {
		if windows {
			return strings.ToUpper(k)
		}
		return k
	}
	values := make(map[string]string)
	for _, pair := range parent {
		if len(pair) == 0 {
			continue
		}
		// A Windows drive environment entry may start with '='.
		i := strings.IndexByte(pair[1:], '=')
		if i < 0 {
			continue
		}
		values[key(pair[:i+1])] = pair
	}
	for k, v := range overrides {
		values[key(k)] = k + "=" + v
	}
	env := make([]string, 0, len(values)) // nil would re-enable inheritance.
	for _, k := range slices.Sorted(maps.Keys(values)) {
		env = append(env, values[k])
	}
	return env
}

func Launch(ctx context.Context, rt gradle.Runtime, app model.Application, stdin io.Reader, stdout, stderr io.Writer) (int, *model.Diagnostic) {
	args := append(slices.Clone([]string(app.VMArgs)), "-cp", rt.Classpath, app.MainClass)
	args = append(args, app.ProgramArgs...)
	return Run(ctx, planner.Invocation{Executable: rt.Java, Args: args, WorkingDir: app.WorkingDir, Env: app.Env, InheritEnv: app.InheritEnv}, stdin, stdout, stderr)
}

func Run(ctx context.Context, invocation planner.Invocation, stdin io.Reader, stdout, stderr io.Writer) (int, *model.Diagnostic) {
	cmd, problem := command.New(ctx, invocation.Executable, invocation.Args, invocation.WorkingDir)
	if problem != nil {
		return 1, problem
	}
	var parent []string
	if invocation.InheritEnv {
		parent = cmd.Environ()
	}
	cmd.Env = environment(parent, invocation.Env, runtime.GOOS == "windows")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	// A child can still exit 0 after an interrupt. Run then returns the
	// cancellation as an error, but the exit status passes through.
	if err == nil || ctx.Err() != nil && cmd.ProcessState != nil && cmd.ProcessState.Success() {
		return 0, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return exit.ExitCode(), nil
	}
	d := model.Error("E_PROCESS_START_FAILED", "Could not start the process.", "Check the working directory, executable and operating system limits.")
	if errors.Is(err, syscall.E2BIG) {
		d = model.Error("E_COMMAND_TOO_LONG", "The command or environment exceeds the OS limit.", "Shorten the classpath or arguments.")
	}
	if exit != nil || ctx.Err() != nil {
		d = model.Error("E_INTERRUPTED", "The process terminated without an exit code.", "Check for a process signal.")
	}
	return 1, &d
}
