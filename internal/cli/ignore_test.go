package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"runs/internal/model"
)

func TestIgnoreUnsupported(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".run"), 0755); err != nil {
		t.Fatal(err)
	}
	wrapper, script := "gradlew", "#!/bin/sh\ntouch marker\n"
	if runtime.GOOS == "windows" {
		wrapper, script = "gradlew.bat", "@echo invoked>marker\r\n"
	}
	for path, content := range map[string]string{
		"settings.gradle": "",
		wrapper:           script,
		".run/app.run.xml": `<configuration name="App" type="Application">
			<option name="MAIN_CLASS_NAME" value="demo.Main"/>
			<option name="SHORTEN_COMMAND_LINE" value="ARGS_FILE"/>
			<option name="VM_PARAMETERS" value="--add-opens java.base/java.lang=ALL-UNNAMED"/>
			<method v="2"/></configuration>`,
		".run/hard.run.xml": `<configuration name="Hard" type="Application">
			<option name="MAIN_CLASS_NAME" value="demo.Main"/>
			<option name="SHORTEN_COMMAND_LINE" value="ARGS_FILE"/>
			<option name="VM_PARAMETERS" value="-jar app.jar"/></configuration>`,
	} {
		if err := os.WriteFile(filepath.Join(root, path), []byte(content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(root)
	out, _ := invoke(t, 0, "list")
	if !strings.Contains(out, "ignorable (SHORTEN_COMMAND_LINE)") || !strings.Contains(out, "unsupported (SHORTEN_COMMAND_LINE)") || !strings.Contains(out, "--ignore-unsupported") {
		t.Fatal(out)
	}
	if doc := jsonCommand(t, 0, "list"); !strings.Contains(doc, `"ignorable":true`) || !strings.Contains(doc, `"status":"unsupported"`) {
		t.Fatal(doc)
	}
	jsonCommand(t, 4, "plan", "App")
	doc := jsonCommand(t, 0, "plan", "App", "--ignore-unsupported")
	for _, part := range []string{`"status":"needs_resolution"`, `"ignoreUnsupported":true`, `"severity":"warning"`, `"--add-opens","java.base/java.lang=ALL-UNNAMED"`} {
		if !strings.Contains(doc, part) {
			t.Fatal(part, doc)
		}
	}
	if doc := jsonCommand(t, 4, "plan", "Hard", "--ignore-unsupported"); !strings.Contains(doc, `"blocked":true`) {
		t.Fatal(doc)
	}
	_, stderr := invoke(t, 0, "plan", "App", "--ignore-unsupported")
	if !strings.Contains(stderr, "Ignoring E_UNSUPPORTED_FIELD") || strings.Contains(stderr, "pass --ignore-unsupported") {
		t.Fatal(stderr)
	}
	_, stderr = invoke(t, 6, "run", "App", "--ignore-unsupported")
	if !strings.Contains(stderr, "run App --trust --ignore-unsupported") {
		t.Fatal(stderr)
	}
	invoke(t, 4, "run", "Hard", "--ignore-unsupported", "--trust")
	invoke(t, 4, "debug", "Hard", "--ignore-unsupported", "--trust")
	for _, command := range []string{"list", "show", "doctor"} {
		invoke(t, 2, command, "App", "--ignore-unsupported")
	}
	if _, err := os.Stat("marker"); !os.IsNotExist(err) {
		t.Fatal("executed the wrapper")
	}
	if out, _ := invoke(t, 0, "__complete", "run", "App", "--ig"); out != "--ignore-unsupported\n" {
		t.Fatal(out)
	}
}

func TestRunnableFilter(t *testing.T) {
	skip := model.Diagnostic{Code: "E_UNSUPPORTED_FIELD", Severity: "error", Field: "SHORTEN_COMMAND_LINE", Ignorable: true}
	hard := model.Diagnostic{Code: "E_UNSUPPORTED_TYPE", Severity: "error", Field: "type"}
	r := inventory{Configurations: []model.Summary{
		{Index: 0, Name: "Blocked", Status: model.Unsupported, Diagnostics: []model.Diagnostic{hard}},
		{Index: 1, Name: "Ignorable", Status: model.Unsupported, Diagnostics: []model.Diagnostic{skip}},
		{Index: 2, Name: "Ready", Status: model.Deferred},
		{Index: 3, Name: "Broken", Status: model.Invalid},
	}}
	p := newPicker(r, options{})
	if p.handle("b") || len(p.rows) != 1 || p.rows[0].Index != 2 || !strings.Contains(p.frame(80, 24), "runnable only") {
		t.Fatal(p.rows)
	}
	p.handle("1")
	if p.handle("\r") {
		t.Fatal("selected a hidden entry by number")
	}
	p.handle("b")
	if len(p.rows) != 4 {
		t.Fatal(p.rows)
	}
	o := options{}
	o.overrides.IgnoreUnsupported = true
	p = newPicker(r, o)
	p.handle("b")
	p.handle("1")
	if len(p.rows) != 2 || !strings.Contains(p.frame(80, 24), "Ignoring SHORTEN_COMMAND_LINE") || !p.handle("\r") || p.rows[p.cursor].Index != 1 {
		t.Fatal(p.rows)
	}
	p = newPicker(r, options{})
	p.handle("/")
	for _, key := range []string{"b", "l"} {
		p.handle(key)
	}
	if p.filter != "bl" || p.runnable {
		t.Fatal("b in the name filter toggled the view")
	}
}
