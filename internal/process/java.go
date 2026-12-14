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

	"runs/internal/gradle"
	"runs/internal/model"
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
	args := append(slices.Clone(app.VMArgs), "-cp", rt.Classpath, app.MainClass)
	args = append(args, app.ProgramArgs...)
	cmd := exec.CommandContext(ctx, rt.Java, args...)
	cmd.Dir = app.WorkingDir
	var parent []string
	if app.InheritEnv {
		parent = cmd.Environ()
	}
	cmd.Env = environment(parent, app.Env, runtime.GOOS == "windows")
	cmd.Stdin, cmd.Stdout, cmd.Stderr = stdin, stdout, stderr
	err := cmd.Run()
	if err == nil {
		return 0, nil
	}
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() >= 0 {
		return exit.ExitCode(), nil
	}
	d := model.Error("E_PROCESS_START_FAILED", "Could not launch Java.", "Check the working directory, Java executable and operating system limits.")
	if errors.Is(err, syscall.E2BIG) {
		d = model.Error("E_COMMAND_TOO_LONG", "The JVM command or environment exceeds the OS limit.", "Shorten the classpath or arguments.")
	}
	if exit != nil {
		d = model.Error("E_INTERRUPTED", "Java terminated without an exit code.", "Check for a process signal.")
	}
	return 1, &d
}
