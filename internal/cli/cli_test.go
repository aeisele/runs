package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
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
		{4, []string{"plan", "Tests"}, []string{"E_UNSUPPORTED_JUNIT_SELECTOR", `"blocked":true`}},
		{2, []string{"show"}, []string{"E_USAGE"}},
		{2, []string{"run", "Tests", "--trust"}, []string{"E_USAGE"}},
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

func TestPassiveCommandsAndTrust(t *testing.T) {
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
	// Even --trust must not turn a passive command into a dynamic query.
	for _, args := range [][]string{{"list"}, {"doctor"}, {"show", "Demo"}, {"plan", "Demo"}} {
		args = append(args, "--root", root, "--trust")
		out, stderr := invoke(t, 0, args...)
		doc := jsonCommand(t, 0, args...)
		if strings.Contains(out+stderr+doc, "private-value") {
			t.Fatal("leaked environment value")
		}
		if args[0] == "plan" {
			for _, part := range []string{`"requiresTrust":true`, `"blocked":false`, `"classpath":"deferred"`, `"status":"needs_resolution"`, "gradlew", "API_KEY", "redacted"} {
				if !strings.Contains(doc, part) {
					t.Errorf("missing %s in %s", part, doc)
				}
			}
		}
		if args[0] == "doctor" && (!strings.Contains(doc, "mvnw") || !strings.Contains(doc, "gradlew")) {
			t.Fatal(doc)
		}
	}
	run := []string{"run", "Demo", "--root", root}
	invoke(t, 6, run...)
	invoke(t, 6, append(run, "--", "--trust")...)
	invoke(t, 5, append(run, "--trust", "--java-home", root)...)
	for _, field := range []string{
		`<option name="WORKING_DIRECTORY" value="missing"/>`,
		`<option name="PROGRAM_PARAMETERS" value="$FilePath$"/>`,
		`<method v="2"><option name="ExternalTool" enabled="true"/></method>`,
		`<option name="VM_PARAMETERS" value="--module=my.module"/>`,
		`<customPlugin/>`,
	} {
		write(file, strings.Replace(config, "</configuration>", field+"</configuration>", 1))
		_, errOut := invoke(t, 4, append(run, "--trust")...)
		if strings.Contains(errOut, "private-value") {
			t.Fatal("environment exposed in diagnostic")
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
	for _, args := range [][]string{{"list"}, {"doctor"}, {"show", "Demo"}, {"plan", "Demo"}} {
		args = append(args, "--root", root)
		out, stderr := invoke(t, 0, args...)
		doc := jsonCommand(t, 0, args...)
		if strings.Contains(out+stderr+doc, "private-value") {
			t.Fatal("exposed Spring override")
		}
		if args[0] == "plan" && (!strings.Contains(doc, "redacted") || !strings.Contains(doc, "additionalParameters") || !strings.Contains(out, "additionalParameters")) {
			t.Fatal(doc)
		}
	}
	invoke(t, 6, run...)
	write(file, strings.Replace(spring, "</configuration>", `<option name="VM_PARAMETERS" value="-Ddb.password=private-value"/></configuration>`, 1))
	invoke(t, 4, append(run, "--trust")...)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatal("passive, blocked or untrusted invocation executed a tool")
	}
	write(file, config)
	_, errOut := invoke(t, 5, append(run, "--trust")...)
	if _, err := os.Stat(marker); err != nil || !strings.Contains(errOut, "E_GRADLE_PROBE_FAILED") {
		t.Fatalf("trusted wrapper did not run: %v %s", err, errOut)
	}
}

func TestOptions(t *testing.T) {
	for _, args := range [][]string{{}, {"unknown"}, {"plan", "Demo", "--", "argument"}, {"show", "Demo", "--module", ":"}, {"plan", "Demo", "--module", "app"}, {"run", "Demo", "--root"}, {"run", "Demo", "--json"}} {
		invoke(t, 2, args...)
	}
	for _, arg := range []string{"--version", "--help"} {
		if out, _ := invoke(t, 0, arg); !strings.Contains(out, "runs") {
			t.Fatalf("empty %s", arg)
		}
	}
}
