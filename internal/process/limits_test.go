package process

import (
	"context"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/aeisele/runs/internal/gradle"
	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

func TestLongClasspath(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	// A native command beyond the host limit must never reach the child
	// with a truncated classpath.
	rt := gradle.Runtime{Java: exe, Classpath: strings.Repeat("x", 4<<20)}
	app := model.Application{WorkingDir: t.TempDir(), MainClass: "NoLaunch"}
	code, d := Launch(context.Background(), rt, app, nil, io.Discard, io.Discard)
	if code == 0 || d == nil || d.Code != "E_COMMAND_TOO_LONG" {
		t.Fatalf("long classpath: %d %+v", code, d)
	}
}

func TestInterruptChild(t *testing.T) {
	if os.Getenv("RUNS_INTERRUPT_CHILD") != "yes" {
		return
	}
	ch := make(chan os.Signal, 1)
	signal.Notify(ch, os.Interrupt)
	if err := os.WriteFile("ready", nil, 0600); err != nil {
		t.Fatal(err)
	}
	select {
	case <-ch:
		os.Exit(42)
	case <-time.After(30 * time.Second):
		os.Exit(99)
	}
}

func TestCancellation(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	dir := t.TempDir()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan int, 1)
	go func() {
		code, _ := Run(ctx, planner.Invocation{Executable: exe, WorkingDir: dir, Args: model.Arguments{"-test.run=^TestInterruptChild$"}, InheritEnv: true, Env: model.Environment{"RUNS_INTERRUPT_CHILD": "yes"}}, nil, io.Discard, io.Discard)
		done <- code
	}()
	timeout := time.After(15 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(dir, "ready")); err == nil {
			break
		}
		select {
		case <-timeout:
			t.Fatal("child did not start")
		case code := <-done:
			t.Fatalf("premature exit %d", code)
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case code := <-done:
		if runtime.GOOS != "windows" && code != 42 || code == 0 || code == 99 {
			t.Fatalf("unexpected exit after cancellation: %d", code)
		}
	case <-time.After(6 * time.Second):
		t.Fatal("child did not stop")
	}
}
