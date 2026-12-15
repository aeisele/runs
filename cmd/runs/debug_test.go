package main

import (
	"bufio"
	"bytes"
	"context"
	"io"
	"net"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"
)

// Reserve a fresh loopback port per test. Only the JVM binds the actual
// debug listener, and the test fails if another process claimed it.
func debugPort(t *testing.T) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	return strconv.Itoa(l.Addr().(*net.TCPAddr).Port)
}

func TestDebug(t *testing.T) {
	f := integration(t, "gradle-java")
	port := debugPort(t)
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, f.binary, "debug", "Example", "--trust", "--port", port)
	cmd.Dir = f.root
	var log bytes.Buffer
	cmd.Stderr = &log
	pipe, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	stream := bufio.NewReader(pipe)
	line, err := stream.ReadString('\n')
	if err != nil || !strings.Contains(line, "Listening for transport dt_socket at address: "+port) {
		cancel()
		cmd.Wait()
		t.Fatalf("Expected JVM suspension, received %q: %v %s", line, err, log.String())
	}
	debugger := exec.CommandContext(ctx, "jdb", "-attach", "127.0.0.1:"+port)
	debugger.Stdin = strings.NewReader("cont\nexit\n")
	transcript, err := debugger.CombinedOutput()
	if err != nil {
		cancel()
		cmd.Wait()
		t.Fatalf("jdb: %v %s", err, transcript)
	}
	out, err := io.ReadAll(stream)
	if wait := cmd.Wait(); err != nil || wait != nil || !strings.Contains(string(out), "resource=from the runtime classpath") || !strings.Contains(log.String(), "suspend=true") {
		t.Fatalf("resume: %v %v %s %s %s", err, wait, transcript, out, log.String())
	}
	outText, stderr := f.cli(t, 42, "debug", "Exit42", "--port", debugPort(t), "--no-suspend", "--trust")
	if !strings.Contains(outText, "Listening for transport") || !strings.Contains(stderr, "suspend=false") {
		t.Fatal(outText, stderr)
	}
}
