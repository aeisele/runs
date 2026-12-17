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
	cmd := exec.CommandContext(ctx, f.binary, "debug", "Example", "--batch", "--port", port)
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
	// Name the socket connector: jdb -attach uses shared memory on Windows.
	// jdb exits 0 even when it cannot attach, so check its transcript.
	debugger := exec.CommandContext(ctx, "jdb", "-connect", "com.sun.jdi.SocketAttach:hostname=127.0.0.1,port="+port)
	debugger.Stdin = strings.NewReader("cont\nexit\n")
	transcript, err := debugger.CombinedOutput()
	if err != nil || !strings.Contains(string(transcript), "VM Started") {
		cancel()
		t.Fatalf("jdb did not attach: %v %s", err, transcript)
	}
	// A JVM that stays suspended outlives a killed runs on Windows and keeps
	// stdout open. Bound the wait instead of blocking until the test timeout.
	rest := make(chan []byte, 1)
	go func() {
		out, _ := io.ReadAll(stream)
		rest <- out
	}()
	var out []byte
	select {
	case out = <-rest:
	case <-time.After(2 * time.Minute):
		cancel()
		t.Fatalf("the JVM did not finish after jdb resumed it: %s %s", transcript, log.String())
	}
	if wait := cmd.Wait(); wait != nil || !strings.Contains(string(out), "resource=from the runtime classpath") || !strings.Contains(log.String(), "suspend=y,address=127.0.0.1:"+port) {
		t.Fatalf("resume: %v %s %s %s", wait, transcript, out, log.String())
	}
	outText, stderr := f.cli(t, 42, "debug", "Exit42", "--port", debugPort(t), "--no-suspend", "--batch")
	if !strings.Contains(outText, "Listening for transport") || !strings.Contains(stderr, "suspend=n,address=127.0.0.1:") {
		t.Fatal(outText, stderr)
	}
}
