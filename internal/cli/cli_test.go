package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"
)

func invoke(t *testing.T, code int, args ...string) (string, string) {
	t.Helper()
	var out, stderr bytes.Buffer
	got := Main(context.Background(), args, nil, &out, &stderr)
	if got != code {
		t.Fatalf("%v: exit %d (want %d)\n%s\n%s", args, got, code, out.String(), stderr.String())
	}
	return out.String(), stderr.String()
}

// answer replaces the terminal prompt with a fixed reply and records the
// questions asked.
func answer(t *testing.T, reply bool) *[]string {
	t.Helper()
	asked := &[]string{}
	saved := prompter
	prompter = func(io.Reader, io.Writer) func(context.Context, string) bool {
		return func(_ context.Context, question string) bool {
			*asked = append(*asked, question)
			return reply
		}
	}
	t.Cleanup(func() { prompter = saved })
	return asked
}

func jsonCommand(t *testing.T, code int, args ...string) string {
	t.Helper()
	out, stderr := invoke(t, code, append(args, "--json")...)
	var doc struct {
		Version int `json:"schemaVersion"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil || doc.Version != 1 || stderr != "" {
		t.Fatalf("%v: expected one schema v1 document, got %q stderr %q", args, out, stderr)
	}
	return out
}

func TestInventoryAndLookup(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "intellij")
	first := jsonCommand(t, 0, "--root", root, "list")
	if second := jsonCommand(t, 0, "list", "--root", root); second != first {
		t.Fatal("unstable JSON")
	}
	var list inventory
	if err := json.Unmarshal([]byte(first), &list); err != nil {
		t.Fatal(err)
	}
	const a = "intellij:.idea/runConfigurations/second.xml#0"
	const b = "intellij:.run/duplicate.run.xml#0"
	const c = "intellij:.run/duplicate.run.xml#1"
	if len(list.Configurations) != 3 || list.Configurations[0].ID != a || list.Configurations[1].ID != b || list.Configurations[2].ID != c || list.Configurations[2].Status != "unsupported" ||
		len(list.Diagnostics) != 1 || list.Diagnostics[0].Code != "E_INVALID_XML" {
		t.Fatal(first)
	}
	for _, tc := range []struct {
		code int
		args []string
		want []string
	}{
		{0, []string{"show", a}, []string{"other.Main"}},
		{0, []string{"show", b}, []string{"demo.Main"}},
		{3, []string{"show", "Duplicate"}, []string{"E_AMBIGUOUS_NAME", a, b}},
		{3, []string{"show", "duplicate"}, []string{"E_CONFIG_NOT_FOUND"}},
		{0, []string{"show", "Tests"}, []string{"E_UNSUPPORTED_JUNIT_SELECTOR", `"launch":{"blocked":true,"steps":[],"diagnostics":[]}`}},
		{2, []string{"show"}, []string{"E_USAGE"}},
		{2, []string{"run", "Tests", "--batch"}, []string{"E_USAGE", "--json"}},
		{2, []string{"plan", "Tests"}, []string{"E_USAGE", "runs show"}},
		{2, []string{"run", "Tests", "--trust"}, []string{"E_USAGE", "--batch"}},
		{2, []string{"list", "--unknown"}, []string{"E_USAGE"}},
	} {
		out := jsonCommand(t, tc.code, append([]string{"--root", root}, tc.args...)...)
		for _, w := range tc.want {
			if !strings.Contains(out, w) {
				t.Errorf("%v: missing %q in %s", tc.args, w, out)
			}
		}
	}
}

func TestPassiveCommandsAndConfirmation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("uses POSIX recording scripts")
	}
	root := t.TempDir()
	write := func(name, data string) {
		t.Helper()
		if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(root, ".run"), 0755); err != nil {
		t.Fatal(err)
	}
	const file = ".run/example.run.xml"
	const config = `<configuration name="Demo" type="Application">
        <option name="MAIN_CLASS_NAME" value="demo.Main"/>
        <option name="PROGRAM_PARAMETERS" value="--token private-value-argument"/>
        <envs><env name="API_KEY" value="private-value"/></envs>
        </configuration>`
	write(file, config)
	write("settings.gradle", "")
	for _, name := range []string{"gradlew", "mvnw", "java", "gradle", "mvn"} {
		write(name, "#!/bin/sh\necho invoked > \"$MARKER\"\nexit 33\n")
	}
	marker := filepath.Join(root, "marker")
	t.Setenv("MARKER", marker)
	t.Setenv("PATH", root)
	t.Setenv("JAVA_HOME", "")
	// Even --batch must not turn a passive command into a dynamic query.
	for _, args := range [][]string{{"list"}, {"doctor"}, {"show", "Demo"}} {
		args = append(args, "--root", root, "--batch")
		out, stderr := invoke(t, 0, args...)
		doc := jsonCommand(t, 0, args...)
		if strings.Contains(out+stderr+doc, "private-value") {
			t.Fatal("leaked environment value")
		}
		if args[0] == "show" {
			for _, part := range []string{`"blocked":false`, `"classpath":"deferred"`, `"status":"needs_resolution"`, "gradlew", "API_KEY", "redacted"} {
				if !strings.Contains(doc, part) {
					t.Errorf("missing %s in %s", part, doc)
				}
			}
			for _, part := range []string{"Running it starts", "1. Gradle finds", "gradlew", "2. Java starts demo.Main", "--token '<redacted>'", "sets API_KEY"} {
				if !strings.Contains(out, part) {
					t.Errorf("missing %s in %s", part, out)
				}
			}
		}
		if args[0] == "doctor" && (!strings.Contains(doc, "mvnw") || !strings.Contains(doc, "gradlew")) {
			t.Fatal(doc)
		}
	}
	run := []string{"run", "Demo", "--root", root}
	// Without a terminal and without --batch nothing can be confirmed.
	_, stderr := invoke(t, 2, run...)
	if !strings.Contains(stderr, "E_CONFIRMATION_REQUIRED") || !strings.Contains(stderr, "--batch") || strings.Contains(stderr, "Gradle finds") {
		t.Fatal(stderr)
	}
	invoke(t, 2, append(run, "--", "--batch")...)
	invoke(t, 5, append(run, "--batch", "--java-home", root)...)
	for _, field := range []string{
		`<option name="WORKING_DIRECTORY" value="missing"/>`,
		`<option name="PROGRAM_PARAMETERS" value="$FilePath$"/>`,
		`<method v="2"><option name="ExternalTool" enabled="true"/></method>`,
		`<option name="VM_PARAMETERS" value="--module=my.module"/>`,
		`<customPlugin/>`,
	} {
		write(file, strings.Replace(config, "</configuration>", field+"</configuration>", 1))
		// Blocked launches never reach the summary or the prompt.
		asked := answer(t, true)
		_, errOut := invoke(t, 4, run...)
		if strings.Contains(errOut, "private-value") || strings.Contains(errOut, "Gradle finds") || len(*asked) != 0 {
			t.Fatal("blocked launch was summarized or exposed the environment", errOut)
		}
	}
	const spring = `<configuration name="Demo" type="SpringBootApplicationConfigurationType">
        <option name="SPRING_BOOT_MAIN_CLASS" value="demo.Main"/>
        <additionalParameters><param>
            <option name="enabled" value="true"/>
            <option name="name" value="db.password"/>
            <option name="value" value="private-value"/>
        </param></additionalParameters>
        </configuration>`
	write(file, spring)
	for _, args := range [][]string{{"list"}, {"doctor"}, {"show", "Demo"}} {
		args = append(args, "--root", root)
		out, stderr := invoke(t, 0, args...)
		doc := jsonCommand(t, 0, args...)
		if strings.Contains(out+stderr+doc, "private-value") {
			t.Fatal("exposed Spring override")
		}
		if args[0] == "show" && (!strings.Contains(doc, "redacted") || !strings.Contains(doc, "additionalParameters") || !strings.Contains(out, "'-Ddb.password=<redacted>' from additionalParameters")) {
			t.Fatal(out, doc)
		}
	}
	// A declined launch shows the commands and starts nothing.
	asked := answer(t, false)
	_, stderr = invoke(t, 1, run...)
	if strings.Contains(stderr, "private-value") || !strings.Contains(stderr, "Run [0] Demo") || !strings.Contains(stderr, "Cancelled") ||
		!strings.Contains(stderr, "'-Ddb.password=<redacted>' from additionalParameters") || len(*asked) != 1 || (*asked)[0] != "Run? [Y/n] " {
		t.Fatal(stderr, *asked)
	}
	// Never ask about a summary that could not be written.
	asked = answer(t, true)
	if code := Main(context.Background(), run, nil, io.Discard, failingWriter{}); code != 1 || len(*asked) != 0 {
		t.Fatal("asked without a visible summary", code)
	}
	write(file, strings.Replace(spring, "</configuration>", `<option name="VM_PARAMETERS" value="-Ddb.password=private-value"/></configuration>`, 1))
	invoke(t, 4, append(run, "--batch")...)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("passive, blocked or declined invocation executed a tool")
	}
	write(file, config)
	asked = answer(t, true)
	_, stderr = invoke(t, 5, run...)
	if _, err := os.Stat(marker); err != nil || !strings.Contains(stderr, "E_GRADLE_PROBE_FAILED") || len(*asked) != 1 {
		t.Fatalf("confirmed wrapper did not run: %v %s", err, stderr)
	}
	// Batch sessions never ask. --quiet hides the summary but not errors.
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
	asked = answer(t, false)
	_, stderr = invoke(t, 5, append(run, "--batch")...)
	if _, err := os.Stat(marker); err != nil || len(*asked) != 0 || !strings.Contains(stderr, "Run [0] Demo") || !strings.Contains(stderr, "The repository wrapper") {
		t.Fatalf("batch: %v %s", err, stderr)
	}
	_, stderr = invoke(t, 5, append(run, "--batch", "--quiet")...)
	if strings.Contains(stderr, "Run [0]") || strings.Contains(stderr, "wrapper") || !strings.Contains(stderr, "E_GRADLE_PROBE_FAILED") {
		t.Fatal(stderr)
	}
}

type failingWriter struct{}

func (failingWriter) Write([]byte) (int, error) { return 0, os.ErrClosed }

func TestConfirmationKeys(t *testing.T) {
	for _, tc := range []struct {
		keys []string
		want bool
	}{
		{[]string{"", "\r"}, true},
		{[]string{"y"}, true},
		{[]string{"Y"}, true},
		{[]string{"", "x", "\r"}, false},
		{[]string{"\x1bn", "\r"}, false},
		{[]string{"up", "\r"}, false},
		{[]string{"esc"}, false},
		{[]string{"\x03"}, false},
		{[]string{}, false},
	} {
		keys := tc.keys
		next := func() (string, error) {
			if len(keys) == 0 {
				return "", io.EOF
			}
			k := keys[0]
			keys = keys[1:]
			return k, nil
		}
		var out bytes.Buffer
		if got := decide(context.Background(), &out, next); got != tc.want {
			t.Errorf("%q => %t", tc.keys, got)
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	if decide(ctx, io.Discard, func() (string, error) { cancel(); return "y", nil }) {
		t.Fatal("answered after cancellation")
	}
	if decide(context.Background(), failingWriter{}, func() (string, error) { return "y", nil }) {
		t.Fatal("confirmed without showing the answer")
	}
	// Input is discarded only once the question is written, so a key
	// typed while that write blocks cannot answer it.
	var events []string
	var out recorder
	out.write = func(p []byte) { events = append(events, "question") }
	open := func() *screen {
		events = append(events, "discard")
		return &screen{restore: func() {}, key: func() (string, error) { return "n", nil }}
	}
	if confirm(context.Background(), &out, "Run? [Y/n] ", open) || !slices.Equal(events[:2], []string{"question", "discard"}) {
		t.Fatal(events)
	}
	events = nil
	if confirm(context.Background(), failingWriter{}, "Run? [Y/n] ", open) || len(events) != 0 {
		t.Fatal("read a key for a question that was not shown:", events)
	}
}

type recorder struct{ write func([]byte) }

func (r *recorder) Write(p []byte) (int, error) {
	r.write(p)
	return len(p), nil
}

func TestOptions(t *testing.T) {
	for _, args := range [][]string{{}, {"--batch"}, {"unknown"}, {"plan", "Demo"}, {"show", "Demo", "--", "argument"}, {"show", "Demo", "--module", ":"}, {"show", "Demo", "--ignore-unsupported"},
		{"run", "Demo", "--module", "app"}, {"run", "Demo", "--root"}, {"run", "Demo", "--json"}, {"run", "Demo", "--trust"}, {"run", "--batch"}, {"show", "--batch"}} {
		invoke(t, 2, args...)
	}
	for _, arg := range []string{"--version", "--help"} {
		if out, _ := invoke(t, 0, arg); !strings.Contains(out, "runs") {
			t.Fatalf("empty %s", arg)
		}
	}
}
