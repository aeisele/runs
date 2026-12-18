package cli

import (
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

// press handles keys that must not leave the picker.
func press(t *testing.T, p *picker, keys ...string) string {
	t.Helper()
	for _, key := range keys {
		if p.handle(key) {
			t.Fatalf("%q left the picker", key)
		}
	}
	return p.frame(80, 24)
}

func TestToggleIgnore(t *testing.T) {
	skip := model.Diagnostic{Code: "E_UNSUPPORTED_FIELD", Severity: "error", Field: "SHORTEN_COMMAND_LINE", Ignorable: true}
	hard := model.Diagnostic{Code: "E_UNSUPPORTED_TYPE", Severity: "error", Field: "type"}
	r := inventory{Configurations: []model.Summary{
		{Index: 0, ID: "a#0", Name: "Blocked", Status: model.Unsupported, Diagnostics: []model.Diagnostic{hard}},
		{Index: 1, ID: "b#0", Name: "Ignorable", Status: model.Unsupported, Diagnostics: []model.Diagnostic{skip}},
		{Index: 2, ID: "c#0", Name: "Ready", Status: model.Deferred},
	}}
	p := newPicker(r, options{})
	if frame := press(t, p, "1"); p.ignore || !strings.Contains(frame, "[ ] i Ignore unsupported") || strings.Contains(frame, "Ignoring") {
		t.Fatal(frame)
	}
	if frame := press(t, p, "i"); !p.ignore || !strings.Contains(frame, "[x] i Ignore unsupported") || !strings.Contains(frame, "Ignoring SHORTEN_COMMAND_LINE") {
		t.Fatal(frame)
	}
	// The runnable view follows the setting and keeps the selected entry.
	if press(t, p, "b", "end"); len(p.rows) != 2 || p.rows[p.cursor].Index != 2 {
		t.Fatal(p.rows)
	}
	if press(t, p, "i"); len(p.rows) != 1 || p.rows[p.cursor].Index != 2 {
		t.Fatal(p.rows)
	}
	if press(t, p, "i"); len(p.rows) != 2 || p.rows[p.cursor].Index != 2 {
		t.Fatal(p.rows, p.cursor)
	}
	// Static plans see the current setting.
	p = newPicker(r, options{command: "run"})
	p.plan = func(i int, action string, ignore bool) planner.Plan { return planner.Plan{Blocked: !ignore} }
	if press(t, p, "b"); len(p.rows) != 0 {
		t.Fatal(p.rows)
	}
	if press(t, p, "i"); len(p.rows) != 3 {
		t.Fatal(p.rows)
	}
	// runs show rejects --ignore-unsupported, so its picker has no toggle.
	p = newPicker(r, options{command: "show"})
	if frame := press(t, p, "i"); p.ignore || strings.Contains(frame, "Ignore unsupported") {
		t.Fatal(frame)
	}
	// Both keys are text in the name filter.
	p = newPicker(r, options{})
	if press(t, p, "/", "w", "i"); p.filter != "wi" || p.ignore || p.workspace {
		t.Fatal(p.filter)
	}
	// Narrow terminals still show every key and state.
	p = newPicker(r, options{})
	press(t, p, "i")
	if frame := p.frame(34, 9); !strings.Contains(frame, "  b Runnable  w Private *i Ignore") {
		t.Fatal(frame)
	}
}

func TestToggleWorkspace(t *testing.T) {
	root := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	app := func(name string) string {
		return `<configuration name="` + name + `" type="Application"><option name="MAIN_CLASS_NAME" value="demo.Main"/><method v="2"/></configuration>`
	}
	workspace := func(configs string) string {
		return `<project version="4"><component name="RunManager">` + configs + `</component></project>`
	}
	const file = ".idea/workspace.xml"
	write(".run/shared.run.xml", app("Shared"))
	write(file, workspace(app("Private")))
	// The blocker below must not depend on an installed Gradle.
	if runtime.GOOS == "windows" {
		write("gradlew.bat", "")
	} else {
		write("gradlew", "")
	}
	loads := 0
	load := func(workspace bool) (choices, *model.Diagnostic) {
		loads++
		r, specs := scan(root, workspace)
		return offer(r, specs, planner.Overrides{}), nil
	}
	start := func(workspace bool) *picker {
		c, _ := load(workspace)
		p := newPicker(c.inventory, options{})
		p.choices, p.load = c, load
		loads = 0
		return p
	}
	p := start(false)
	if frame := press(t, p, "down", "right", "b", "b"); loads != 0 || len(p.rows) != 1 || !strings.Contains(frame, "[ ] w Private") {
		t.Fatal("read private configurations before the toggle:", loads, frame)
	}
	// Private entries sort first and shift the numbers. The selected entry
	// stays selected and a pending number is dropped.
	if frame := press(t, p, "0", "w"); len(p.rows) != 2 || p.rows[p.cursor].Name != "Shared" || p.rows[p.cursor].Index != 1 || p.digits != "" || !strings.Contains(frame, "[x] w Private") {
		t.Fatal(frame)
	}
	if frame := press(t, p, "up"); !strings.Contains(frame, "Private (saved)") || p.specs[p.rows[p.cursor].Index].Name != "Private" {
		t.Fatal(frame)
	}
	if press(t, p, "w"); len(p.rows) != 1 || p.rows[p.cursor].Name != "Shared" || p.rows[0].Index != 0 || len(p.specs) != 1 {
		t.Fatal(p.rows)
	}
	// The name filter survives a rescan.
	if frame := press(t, p, "/", "p", "r", "i", "\r", "w"); len(p.rows) != 1 || p.rows[0].Name != "Private" {
		t.Fatal(frame)
	}
	// A toggle without effect is explained until the next key.
	write(file, workspace(""))
	p = start(false)
	blocker := "E_GRADLE_PROJECT" // of the selected entry
	if frame := press(t, p, "w"); !strings.Contains(frame, "No private configurations in .idea/workspace.xml.") || !strings.Contains(frame, blocker) {
		t.Fatal(frame)
	}
	// Small terminals show it in place of the key hints.
	if frame := p.frame(80, 10); !strings.Contains(frame, "No private configurations") || !strings.Contains(frame, blocker) {
		t.Fatal(frame)
	}
	if frame := press(t, p, "down"); strings.Contains(frame, "No private configurations") {
		t.Fatal(frame)
	}
	write(file, "<bad>")
	p = start(false)
	if frame := press(t, p, "w"); !strings.Contains(frame, "E_INVALID_XML  Malformed or unsupported private workspace.") || len(p.rows) != 1 {
		t.Fatal(frame)
	}
	// Without an accessible root nothing changes.
	p = start(false)
	p.load = func(bool) (choices, *model.Diagnostic) {
		d := model.Error("E_ROOT_NOT_FOUND", "No accessible project root.", "")
		return choices{}, &d
	}
	if frame := press(t, p, "w"); p.workspace || len(p.rows) != 1 || !strings.Contains(frame, "E_ROOT_NOT_FOUND") || !strings.Contains(frame, "[ ] w Private") {
		t.Fatal(frame)
	}
	// Without shared configurations, leaving out the private ones keeps
	// the picker open with an empty list that cannot be confirmed.
	write(file, workspace(app("Private")))
	if err := os.RemoveAll(filepath.Join(root, ".run")); err != nil {
		t.Fatal(err)
	}
	p = start(true)
	if frame := press(t, p, "w", "\r", "down", "r"); len(p.rows) != 0 || !strings.Contains(frame, "No shared configurations. Press w to include private ones.") {
		t.Fatal(frame)
	}
	if press(t, p, "w"); !p.handle("\r") || !p.accepted || p.rows[p.cursor].Name != "Private" {
		t.Fatal(p.rows)
	}
}

// The settings toggled in the picker are returned with the choice.
func TestPickConfigurationToggles(t *testing.T) {
	list := func(workspace bool) (choices, *model.Diagnostic) {
		r := inventory{workspace: workspace, Configurations: []model.Summary{{Index: 0, ID: "b#0", Name: "Shared", Status: model.Deferred}}}
		if workspace {
			r.Configurations = []model.Summary{{Index: 0, ID: "a#0", Name: "Private", Workspace: "saved", Status: model.Deferred}, {Index: 1, ID: "b#0", Name: "Shared", Status: model.Deferred}}
		}
		return choices{inventory: r}, nil
	}
	initial, _ := list(false)
	for _, test := range []struct {
		last     string
		accepted bool
	}{{"\r", true}, {"q", false}} {
		keys := []string{"w", "i", "", test.last}
		restored := false
		term := &screen{
			size:    func() (int, int) { return 80, 24 },
			restore: func() { restored = true },
			key: func() (string, error) {
				key := keys[0]
				keys = keys[1:]
				return key, nil
			},
		}
		var out strings.Builder
		p := pickConfiguration(context.Background(), term, &out, initial, options{command: "run"}, list)
		if p.accepted != test.accepted || !p.workspace || !p.ignore || p.rows[p.cursor].Index != 1 || !restored {
			t.Fatal(test.last, p.accepted, p.workspace, p.ignore, p.rows)
		}
	}
}

// The first frame explains an empty workspace or an empty list.
func TestInitialNotice(t *testing.T) {
	shared := []model.Summary{{ID: "a#0", Name: "Shared", Status: model.Deferred}}
	broken := model.Error("E_CONFIG_READ", "Cannot read configuration path.", "")
	private, other := broken, broken
	private.Source, other.Source = ".idea/workspace.xml", ".run/bad.run.xml"
	for _, test := range []struct {
		r    inventory
		want string
	}{
		{inventory{Configurations: shared}, "Enter run"},
		{inventory{Configurations: shared, Diagnostics: []model.Diagnostic{other}}, "Enter run"},
		{inventory{Configurations: shared, workspace: true}, "No private configurations in .idea/workspace.xml."},
		{inventory{Configurations: shared, workspace: true, Diagnostics: []model.Diagnostic{other, private}}, "Cannot read configuration path.  .idea/workspace.xml"},
		{inventory{Diagnostics: []model.Diagnostic{other}}, "Cannot read configuration path.  .run/bad.run.xml"},
		{inventory{workspace: true, Diagnostics: []model.Diagnostic{other, private}}, "Cannot read configuration path.  .idea/workspace.xml"},
	} {
		term := &screen{size: func() (int, int) { return 80, 24 }, restore: func() {}, key: func() (string, error) { return "q", nil }}
		var out strings.Builder
		pickConfiguration(context.Background(), term, &out, choices{inventory: test.r}, options{command: "run"}, nil)
		if !strings.Contains(out.String(), test.want) || !strings.Contains(out.String(), "q Quit") {
			t.Fatal(test.want, out.String())
		}
	}
}
