package cli

import (
	"fmt"
	"runs/internal/model"
	"strings"
	"testing"
)

func TestScreenNavigation(t *testing.T) {
	var r inventory
	for i := 0; i < 28; i++ {
		r.Configurations = append(r.Configurations, model.Summary{Index: i, Name: fmt.Sprintf("App %02d", i), ID: fmt.Sprintf("id#%d", i), Kind: "application", Status: model.Deferred})
	}
	p := newPicker(r, options{})
	if frame := p.frame(83, 20); !strings.Contains(frame, "›    0  App 00") || !strings.Contains(frame, "[ Show ]") {
		t.Fatal(frame)
	}
	p.handle("down")
	p.handle("pgdn")
	if p.cursor != 1+p.page {
		t.Fatal(p.cursor)
	}
	p.handle("end")
	if frame := p.frame(38, 10); !strings.Contains(frame, "›   27  App 27") {
		t.Fatal(frame)
	}
	p.handle("home")
	p.handle("up")
	if p.cursor != 0 {
		t.Fatal(p.cursor)
	}
	p.handle("left")
	if p.action() != "debug" {
		t.Fatal(p.action())
	}
	for _, key := range []string{"right", "\t", "right", "/", "P", " ", "2", "1", "\x7f", "5", "\r"} {
		if p.handle(key) {
			t.Fatal(key)
		}
	}
	if p.action() != "run" || len(p.rows) != 1 || p.rows[0].Index != 25 {
		t.Fatal(p.action(), p.rows)
	}
	p.handle("0")
	if p.handle("\n") {
		t.Fatal("unmatched number accepted")
	}
	p.handle("esc")
	p.handle("esc")
	p.handle("1")
	p.handle("8")
	if !p.handle("\n") || !p.accepted || p.cursor != 18 {
		t.Fatal(p)
	}
}

func TestScreenSafety(t *testing.T) {
	t.Setenv("NO_COLOR", "1")
	r := inventory{Root: "\x1b]danger", Configurations: []model.Summary{{Name: "\x1b[2J", ID: "hello\nworld", Workspace: "saved", Diagnostics: []model.Diagnostic{{Field: "VM_PARAMETERS", Message: "unsupported"}}}}}
	p := newPicker(r, options{command: "show"})
	p.handle("d")
	frame := p.frame(80, 24)
	if p.action() != "show" || !strings.Contains(frame, "\x1b[7m") || !strings.Contains(frame, "Private (saved)") || !strings.Contains(frame, "VM_PARAMETERS") || strings.Contains(frame, "\x1b[2J") || strings.Contains(frame, "\x1b]") || strings.Contains(frame, "\n") {
		t.Fatal(frame)
	}
	p.frame(10, 4)
	if p.handle("\r") {
		t.Fatal("accepted invisible selection")
	}
	p.frame(80, 24)
	p.handle("/")
	p.handle("ä")
	if p.handle("\n") || p.handle("\n") || !strings.Contains(p.frame(80, 24), "No matches") {
		t.Fatal("selected empty filter")
	}
	if p.handle("esc") || !p.handle("esc") || p.accepted {
		t.Fatal("escape did not clear and cancel")
	}
	if !newPicker(r, options{trust: true}).handle("\x03") {
		t.Fatal("Ctrl-C did not cancel")
	}
}
