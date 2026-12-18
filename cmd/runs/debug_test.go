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

// resume attaches jdb to a suspended JVM, lets it continue and returns the
// transcript. jdb runs a command as soon as it reads one, and answers "Nothing
// suspended" until it has handled the start event of the JVM. Its prompt names
// the suspended thread after that, as in "main[1] ".
func resume(ctx context.Context, port string) (string, error) {
	// jdb translates its messages. Name the socket connector, because
	// jdb -attach uses shared memory on Windows.
	cmd := exec.CommandContext(ctx, "jdb", "-J-Duser.language=en", "-connect", "com.sun.jdi.SocketAttach:hostname=127.0.0.1,port="+port)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return "", err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return "", err
	}
	cmd.Stderr = cmd.Stdout
	if err := cmd.Start(); err != nil {
		return "", err
	}
	var transcript strings.Builder
	chunk := make([]byte, 4096)
	for {
		n, err := stdout.Read(chunk)
		transcript.Write(chunk[:n])
		_, started, ok := strings.Cut(transcript.String(), "VM Started")
		if err != nil || ok && strings.Contains(started, "[1] ") {
			break
		}
	}
	// Either can fail if jdb is gone. Its transcript and status say why.
	io.WriteString(stdin, "cont\nexit\n")
	stdin.Close()
	io.Copy(&transcript, stdout)
	return transcript.String(), cmd.Wait()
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
	// jdb exits 0 even when it cannot attach, so check its transcript.
	transcript, err := resume(ctx, port)
	if err != nil || !strings.Contains(transcript, "VM Started") || strings.Contains(transcript, "Nothing suspended") {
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
