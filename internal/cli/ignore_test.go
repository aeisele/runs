package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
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
			<method v="2">
				<option name="RunConfigurationTask" enabled="true" run_configuration_name="Database"/>
				<option name="RunConfigurationTask" enabled="true" run_configuration_name="Cache"/>
				<option name="Gradle.BeforeRunTask" enabled="true" tasks="seed -Ptoken=hidden"/>
			</method></configuration>`,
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
	// show describes the launch without --ignore-unsupported.
	doc := jsonCommand(t, 0, "show", "App")
	for _, part := range []string{`"status":"unsupported"`, `"ignorable":true`, `"blocked":true`, `"--add-opens","java.base/java.lang=ALL-UNNAMED"`} {
		if !strings.Contains(doc, part) {
			t.Fatal(part, doc)
		}
	}
	invoke(t, 4, "run", "App", "--batch")
	asked := answer(t, false)
	_, stderr := invoke(t, 1, "run", "App", "--ignore-unsupported")
	if !strings.Contains(stderr, "Ignoring E_UNSUPPORTED_FIELD") || !strings.Contains(stderr, "SHORTEN_COMMAND_LINE") || strings.Contains(stderr, "pass --ignore-unsupported") ||
		!strings.Contains(stderr, "--add-opens java.base/java.lang=ALL-UNNAMED -cp") || len(*asked) != 1 {
		t.Fatal(stderr)
	}
	invoke(t, 4, "run", "Hard", "--ignore-unsupported", "--batch")
	invoke(t, 4, "debug", "Hard", "--ignore-unsupported", "--batch")
	for _, command := range []string{"list", "show", "doctor"} {
		invoke(t, 2, command, "App", "--ignore-unsupported")
	}
	if _, err := os.Stat("marker"); !os.IsNotExist(err) {
		t.Fatal("executed the wrapper")
	}
	if out, _ := invoke(t, 0, "__complete", "run", "App", "--ig"); out != "--ignore-unsupported\n" {
		t.Fatal(out)
	}
	// Dropped settings are reported even when --quiet hides the summary.
	_, stderr = invoke(t, 5, "run", "App", "--ignore-unsupported", "--batch", "--quiet")
	if !strings.Contains(stderr, "Ignoring E_UNSUPPORTED_FIELD") || strings.Contains(stderr, "Run [") || strings.Contains(stderr, "hidden") {
		t.Fatal(stderr)
	}
	// Each dropped before-launch task is named, even two of the same type.
	if strings.Count(stderr, "Ignoring E_UNSUPPORTED_BEFORE_STEP") != 3 {
		t.Fatal(stderr)
	}
	for _, field := range []string{"[method#0/RunConfigurationTask]", "[method#1/RunConfigurationTask]", "[method#2/Gradle.BeforeRunTask]"} {
		if !strings.Contains(stderr, field) {
			t.Fatal(field, stderr)
		}
	}
	if _, err := os.Stat("marker"); err != nil {
		t.Fatal("batch launch did not run the wrapper", err)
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
	// Without plans, build invocations cannot be debugged. Switching the
	// action keeps the selected entry.
	builds := inventory{Configurations: []model.Summary{
		{Index: 0, ID: "a#0", Name: "Tasks", Kind: "gradle", Status: model.Supported},
		{Index: 1, ID: "b#0", Name: "App", Kind: "application", Status: model.Deferred},
	}}
	p = newPicker(builds, options{})
	p.handle("b")
	p.handle("down")
	if p.handle("d"); len(p.rows) != 1 || p.rows[p.cursor].Index != 1 {
		t.Fatal(p.rows)
	}
	if p.handle("s"); len(p.rows) != 2 || p.rows[p.cursor].Index != 1 {
		t.Fatal(p.rows, p.cursor)
	}
	// With static plans, missing local prerequisites also block.
	p = newPicker(r, options{})
	p.specs = make([]model.RunSpec, 4)
	p.plan = func(i int, action string, ignore bool) planner.Plan {
		if i == 2 {
			missing := model.Error("E_TOOL_NOT_FOUND", "Gradle is not installed.", "")
			return planner.Plan{Blocked: true, Diagnostics: []model.Diagnostic{missing}}
		}
		return planner.Plan{Blocked: i != 1 || action == "debug"}
	}
	p.handle("b")
	if len(p.rows) != 1 || p.rows[0].Index != 1 {
		t.Fatal(p.rows)
	}
	// The runnable view follows the selected action.
	if p.handle("d"); len(p.rows) != 0 || !strings.Contains(p.frame(80, 24), "Nothing is runnable") {
		t.Fatal("debug kept an entry it cannot start:", p.rows)
	}
	if p.handle("r"); len(p.rows) != 1 || p.rows[0].Index != 1 {
		t.Fatal(p.rows)
	}
	p.handle("b")
	p.handle("end")
	p.handle("up")
	if frame := p.frame(80, 24); !strings.Contains(frame, "E_TOOL_NOT_FOUND  Gradle is not installed.") {
		t.Fatal(frame)
	}
	// An ignored setting does not hide a blocker that remains.
	o = options{}
	o.overrides.IgnoreUnsupported = true
	p = newPicker(r, o)
	p.specs = make([]model.RunSpec, 4)
	p.plan = func(i int, action string, ignore bool) planner.Plan {
		missing := model.Error("E_TOOL_NOT_FOUND", "Gradle is not installed.", "")
		return planner.Plan{Blocked: true, Diagnostics: []model.Diagnostic{skip, missing}}
	}
	p.handle("1")
	if frame := p.frame(80, 24); !strings.Contains(frame, "E_TOOL_NOT_FOUND  Gradle is not installed.") || strings.Contains(frame, "Ignoring") {
		t.Fatal(frame)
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
