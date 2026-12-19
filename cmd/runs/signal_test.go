package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// Every child logs its start and, if nothing stops it, its own end. It
// gives up by itself, so a failing test leaves nothing running.
const (
	waits = `echo $$ > "$LOG.pid"
echo started >> "$LOG"
i=0
while [ $i -lt 100 ]; do sleep 0.1; i=$((i+1)); done
echo abandoned >> "$LOG"
`
	// An answer to both Gradle queries that names a stand-in for Java.
	answers = `echo query >> "$LOG"
for arg in "$@"; do
  case "$arg" in -PrunsProbeRequest=*) cp response.json "$(dirname "${arg#*=}")/response.json" ;; esac
done
`
)

// A signal sent to runs alone must not leave the process it started behind.
func TestTerminationStopsChild(t *testing.T) {
	binary := signalBinary(t)
	const build, application = "gradle-tasks/.run/Record.run.xml", "gradle-java/.run/Example.run.xml"
	for _, tc := range []struct {
		name, config, gradlew, java string
		code                        int
		log                         string
	}{
		{"build", build, "trap 'echo stopped >> \"$LOG\"; exit 42' INT\n" + waits, "", 42, "started stopped"},
		{"build exiting 0", build, "trap 'echo stopped >> \"$LOG\"; exit 0' INT\n" + waits, "", 0, "started stopped"},
		{"build ignoring the interrupt", build, "trap '' INT\n" + waits, "", 1, "started"},
		{"query", application, "trap 'echo stopped >> \"$LOG\"; exit 0' INT\n" + waits, "", 5, "started stopped"},
		{"java", application, answers, "trap 'echo stopped >> \"$LOG\"; exit 42' INT\n" + waits, 42, "query query started stopped"},
	} {
		for _, sig := range []os.Signal{os.Interrupt, syscall.SIGTERM, syscall.SIGHUP} {
			t.Run(tc.name+" "+sig.String(), func(t *testing.T) {
				var stderr bytes.Buffer
				l := startSignalled(t, binary, tc.config, tc.gradlew, tc.java, &stderr)
				l.await(t, func() bool { return strings.Contains(l.log(), "started") })
				if err := l.cmd.Process.Signal(sig); err != nil {
					t.Fatal(err)
				}
				err := l.cmd.Wait()
				var exit *exec.ExitError
				if err != nil && !errors.As(err, &exit) || l.cmd.ProcessState.ExitCode() != tc.code {
					t.Errorf("got %v, want exit %d\n%s", err, tc.code, stderr.String())
				}
				l.childGone(t)
				// runs waits for the child, so the log is complete by now.
				if got := l.log(); got != tc.log {
					t.Errorf("child log %q, want %q", got, tc.log)
				}
				if strings.Contains(stderr.String(), "E_PROCESS_START_FAILED") {
					t.Errorf("an interrupted child is not a failed start:\n%s", stderr.String())
				}
				if left, err := os.ReadDir(l.temp); err != nil || len(left) != 0 {
					t.Errorf("temporary files left: %v %v", left, err)
				}
			})
		}
	}
}

// nohup starts runs with SIGHUP ignored, so that a launch outlives its
// terminal. Listening for the signal would undo that.
func TestIgnoredHangupKeepsChild(t *testing.T) {
	t.Setenv("RUNS", signalBinary(t))
	script := filepath.Join(t.TempDir(), "ignoring")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntrap '' HUP\nexec \"$RUNS\" \"$@\"\n"), 0755); err != nil {
		t.Fatal(err)
	}
	gradlew := "trap 'echo stopped >> \"$LOG\"; exit 42' INT\necho started >> \"$LOG\"\ni=0\nwhile [ ! -e \"$LOG.sent\" ] && [ $i -lt 100 ]; do sleep 0.1; i=$((i+1)); done\nsleep 0.5\necho finished >> \"$LOG\"\n"
	var stderr bytes.Buffer
	l := startSignalled(t, script, "gradle-tasks/.run/Record.run.xml", gradlew, "", &stderr)
	l.await(t, func() bool { return l.log() == "started" })
	if err := l.cmd.Process.Signal(syscall.SIGHUP); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(l.logFile+".sent", nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := l.cmd.Wait(); err != nil || l.log() != "started finished" {
		t.Errorf("got %v and child log %q\n%s", err, l.log(), stderr.String())
	}
}

// A reader that stopped reading the diagnostics must not keep runs from
// ending. One signal has to do, because runs takes it from the system.
func TestTerminationWithBlockedOutput(t *testing.T) {
	binary := signalBinary(t)
	for _, tc := range []struct {
		name, config, gradlew, java string
		ready                       func(signalled) bool
		log                         string
	}{
		// A child that the interrupt ends has no exit status, which runs reports.
		{"after the child", "gradle-tasks/.run/Record.run.xml", "echo $$ > \"$LOG.pid\"\necho started >> \"$LOG\"\nexec sleep 10\n", "",
			func(l signalled) bool { return l.log() == "started" }, "started"},
		// runs warns about dropped dependencies between the queries, which
		// end with the removal of their files, and Java.
		{"before java", "gradle-java/.run/Example.run.xml", answers, waits, func(l signalled) bool {
			left, err := os.ReadDir(l.temp)
			return l.log() == "query query" && err == nil && len(left) == 0
		}, "query query"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			reader, writer, err := os.Pipe()
			if err != nil {
				t.Fatal(err)
			}
			defer reader.Close()
			defer writer.Close()
			if err := writer.SetWriteDeadline(time.Now().Add(200 * time.Millisecond)); err != nil {
				t.Fatal(err)
			}
			if n, err := writer.Write(make([]byte, 4<<20)); !errors.Is(err, os.ErrDeadlineExceeded) {
				t.Fatalf("filled the pipe with %d bytes: %v", n, err)
			}
			l := startSignalled(t, binary, tc.config, tc.gradlew, tc.java, writer, "--quiet")
			l.await(t, func() bool { return tc.ready(l) })
			if err := l.cmd.Process.Signal(syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			timer := time.AfterFunc(8*time.Second, func() { l.cmd.Process.Kill() })
			defer timer.Stop()
			if err := l.cmd.Wait(); l.cmd.ProcessState.ExitCode() != 1 {
				t.Errorf("got %v, want exit 1", err)
			}
			l.childGone(t)
			if got := l.log(); got != tc.log {
				t.Errorf("child log %q, want %q", got, tc.log)
			}
		})
	}
}

func signalBinary(t *testing.T) string {
	t.Helper()
	if runtime.GOOS == "windows" {
		t.Skip("Windows has no SIGTERM to send")
	}
	// Catching SIGHUP resets it for children, also if the tests run in nohup.
	hangups := make(chan os.Signal, 1)
	signal.Notify(hangups, syscall.SIGHUP)
	t.Cleanup(func() { signal.Stop(hangups) })
	binary := filepath.Join(t.TempDir(), "runs")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	return binary
}

type signalled struct {
	cmd           *exec.Cmd
	logFile, temp string
}

func (l signalled) log() string {
	data, _ := os.ReadFile(l.logFile)
	return strings.Join(strings.Fields(string(data)), " ")
}

func (l signalled) await(t *testing.T, ready func() bool) {
	t.Helper()
	for deadline := time.Now().Add(15 * time.Second); !ready(); time.Sleep(10 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatalf("the launch did not get far enough: %q", l.log())
		}
	}
}

// childGone checks the process itself: a log cannot tell a killed child
// from one that is still waiting.
func (l signalled) childGone(t *testing.T) {
	t.Helper()
	data, err := os.ReadFile(l.logFile + ".pid")
	if os.IsNotExist(err) {
		return // no child got as far as waiting
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil {
		t.Fatal(err)
	}
	child, err := os.FindProcess(pid)
	if err != nil {
		t.Fatal(err)
	}
	if err := child.Signal(syscall.Signal(0)); !errors.Is(err, os.ErrProcessDone) {
		t.Errorf("child %d is still there: %v", pid, err)
	}
}

// startSignalled launches a configuration with scripts in place of Gradle
// and Java.
func startSignalled(t *testing.T, binary, config, gradlew, java string, stderr io.Writer, flags ...string) signalled {
	t.Helper()
	root := t.TempDir()
	l := signalled{logFile: filepath.Join(root, "log"), temp: t.TempDir()}
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", config))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{".run", "work dir"} {
		if err := os.Mkdir(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	response, err := json.Marshal(map[string]any{
		"projects":  []map[string]any{{"path": ":", "name": "example", "directory": root, "sourceSets": []string{"main"}}},
		"classpath": []string{root},
		"java":      filepath.Join(root, "java"),
		"ignored":   []string{"INCLUDE_PROVIDED_SCOPE"},
	})
	if err != nil {
		t.Fatal(err)
	}
	for name, body := range map[string]string{
		".run/Test.run.xml": string(data),
		"settings.gradle":   "",
		"response.json":     string(response),
		"gradlew":           "#!/bin/sh\n" + gradlew,
		"java":              "#!/bin/sh\n" + java,
	} {
		if err := os.WriteFile(filepath.Join(root, name), []byte(body), 0755); err != nil {
			t.Fatal(err)
		}
	}
	l.cmd = exec.Command(binary, append([]string{"run", "0", "--batch", "--root", root}, flags...)...)
	l.cmd.Env = append(os.Environ(), "TMPDIR="+l.temp, "LOG="+l.logFile)
	l.cmd.Stderr = stderr
	// Do not wait for a child left behind to close stderr.
	l.cmd.WaitDelay = time.Second
	if err := l.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.cmd.Process.Kill() })
	return l
}
