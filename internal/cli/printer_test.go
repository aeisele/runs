package cli

import (
	"bytes"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

var sgr = regexp.MustCompile("\x1b\\[[0-9;]*m")

// render prints once as on a terminal of the given width. The result has no
// SGR sequences, which must not change the text.
func render(t *testing.T, width int, show func(printer)) string {
	t.Helper()
	var plain, styled bytes.Buffer
	show(printer{Writer: &plain, width: width})
	show(printer{Writer: &styled, width: width, color: true})
	if strings.Contains(plain.String(), "\x1b") || !strings.Contains(styled.String(), "\x1b[") || sgr.ReplaceAllString(styled.String(), "") != plain.String() {
		t.Fatalf("styling changed the text\n%q\n%q", plain.String(), styled.String())
	}
	return plain.String()
}

func TestWrap(t *testing.T) {
	words := []string{"gradle", "'two words'", "''", "a", strings.Repeat("x", 60), "语言语言", "end"}
	if got := (printer{}).wrap(words, 4, 4, ` \`); got != strings.Join(words, " ") {
		t.Errorf("wrapped without a terminal: %q", got)
	}
	// Narrow terminals still break between arguments and mark each break.
	for width := 1; width < 130; width++ {
		got := printer{width: width}.wrap(words, 4, 4, ` \`)
		if regexp.MustCompile(` \\\n *`).ReplaceAllString(got, " ") != strings.Join(words, " ") {
			t.Fatalf("width %d changed the words: %q", width, got)
		}
		for i, line := range strings.Split(got, "\n") {
			if i == 0 {
				line = "    " + line
			}
			if cells(line) >= width && strings.Contains(strings.TrimSpace(strings.TrimSuffix(line, ` \`)), " ") && width > 20 {
				t.Errorf("width %d: %q is too long", width, line)
			}
		}
	}
}

// An argument that fits the terminal is not broken by the indentation.
func TestWrapMovesLongWordsLeft(t *testing.T) {
	const jdwp = "-agentlib:jdwp=transport=dt_socket,server=y,suspend=y,address=127.0.0.1:5005"
	got := render(t, 80, func(p printer) {
		step(p, 1, "Java", []string{"java", jdwp, "demo.Main"}, "/p", "inherited")
	})
	if !strings.Contains(got, jdwp) {
		t.Fatal(got)
	}
	for _, line := range strings.Split(got, "\n") {
		if cells(line) >= 80 {
			t.Errorf("%d cells: %q", cells(line), line)
		}
	}
}

func TestCells(t *testing.T) {
	for text, want := range map[string]int{"plain ·": 7, "✅ a": 4, "⭐⚡": 4, "🚀": 2, "语": 2, "e\u0301": 1, "⚙": 1, "✓": 1} {
		if got := cells(text); got != want {
			t.Errorf("%q is %d cells, want %d", text, got, want)
		}
	}
}

// count discards text, which a failing test could make very large.
type count int

func (c *count) Write(b []byte) (int, error) { *c += count(len(b)); return len(b), nil }

func TestTableBoundsPadding(t *testing.T) {
	long := strings.Repeat("n", 100_000)
	rows := []model.Summary{{Name: long, ID: "id#0", Kind: "application", Status: model.Deferred}}
	for i := 1; i < 1000; i++ {
		rows = append(rows, model.Summary{Index: i, Name: "a", ID: "id", Type: "T", Status: model.Deferred})
	}
	for _, width := range []int{0, 80} {
		var size count
		printer{Writer: &size, width: width}.table(rows)
		if size > 400_000 {
			t.Errorf("width %d printed %d bytes", width, size)
		}
	}
	got := render(t, 0, func(p printer) { p.table(rows[:2]) })
	if !strings.Contains(got, long+"  Application") || !strings.Contains(got, "1  a"+strings.Repeat(" ", 61)+"T  ") {
		t.Error("a long name must stay complete and shift only its own row")
	}
}

func TestProse(t *testing.T) {
	for in, want := range map[string]int{"": 1, "a  b": 3, "run [--batch [--quiet]] [--port N] x": 4, "] a b": 3, "[ a b": 1, `try "My App" now`: 3} {
		if got := prose(in); len(got) != want || strings.Join(got, " ") != in {
			t.Errorf("%q => %q", in, got)
		}
	}
}

func TestTable(t *testing.T) {
	rows := []model.Summary{
		{Index: 0, Name: "语言", ID: "id#0", Kind: "application", Status: model.Deferred},
		{Index: 1, Name: "", ID: "id#1", Kind: "gradle", Status: model.Supported, Workspace: "saved"},
		{Index: 2, Name: "\x1b[2J", ID: "id#2", Kind: "junit", Status: model.Unsupported, JUnit: &model.JUnit{Selector: "class", Class: "demo.T", Module: "m"},
			Diagnostics: []model.Diagnostic{{Severity: "error", Field: "X"}}},
	}
	show := func(p printer) { p.table(rows) }
	wide := `#  Name       Kind         Status            Full ID  Details
0  语言       Application  needs resolution  id#0
1             Gradle       supported         id#1     private, saved
2  "\x1b[2J"  JUnit        unsupported (X)   id#2     demo.T  [m]
`
	for _, width := range []int{0, 70} {
		if got := render(t, width, show); got != wide {
			t.Errorf("width %d\n%s", width, got)
		}
	}
	stacked := `#  Name       Kind         Status
   Full ID  Details
0  语言       Application  needs resolution
   id#0
1             Gradle       supported
   id#1     private, saved
2  "\x1b[2J"  JUnit        unsupported (X)
   id#2     demo.T  [m]
`
	if got := render(t, 60, show); got != stacked {
		t.Error(got)
	}
	separate := `#  Name       Kind         Status
   Full ID
   Details
0  语言       Application  needs resolution
   id#0
1             Gradle       supported
   id#1
   private, saved
2  "\x1b[2J"  JUnit        unsupported (X)
   id#2
   demo.T  [m]
`
	if got := render(t, 25, show); got != separate {
		t.Error(got)
	}
	// An incomplete JUnit entry still names its module.
	rows[2].JUnit.Class = ""
	if got := render(t, 0, show); !strings.Contains(got, "id#2     [m]\n") {
		t.Error(got)
	}
	var b bytes.Buffer
	printer{Writer: &b, color: true}.table(rows)
	if !strings.Contains(b.String(), "\x1b[32msupported") || !strings.Contains(b.String(), "\x1b[1;31munsupported") || strings.Contains(b.String(), "\x1b[2J") {
		t.Errorf("%q", b.String())
	}
}

func TestDiagnosticsText(t *testing.T) {
	ds := []model.Diagnostic{
		{Code: "E_A", Severity: "error", Message: "No  match.", Source: "a\nb", Field: "F", Hint: "First\nSecond", Candidates: []string{"x y", "z"}},
		{Code: "E_B", Severity: "warning", Message: "Dropped.", Field: "G", Hint: "hidden"},
	}
	want := "E_A  No  match.\n  in \"a\\nb\" [F]\n  First\n  Second\n  x y, z\nIgnoring E_B  Dropped.\n  in [G]\n"
	if got := render(t, 0, func(p printer) { p.diagnostics(ds) }); got != want {
		t.Errorf("%q", got)
	}
}

// Repository data must not forge lines, not even through a label.
func TestConfigurationEscapesData(t *testing.T) {
	forged := "x\r\n  Full ID  fake\x1b[2J"
	spec := model.RunSpec{Summary: model.Summary{Name: forged, ID: forged, Type: forged, Status: model.Unsupported, Workspace: "saved", JUnit: &model.JUnit{Selector: forged, Class: forged, Module: forged}},
		Application: &model.Application{MainClass: forged, Module: forged, WorkingDir: forged, Env: model.Environment{forged: ""}, ProgramArgs: []string{forged}, VMArgs: []string{forged}, Defaulted: []string{"a"}}}
	got := render(t, 0, func(p printer) { p.configuration(spec); p.table([]model.Summary{spec.Summary}) })
	if strings.Contains(got, "\r") || strings.Contains(got, "\n  Full ID  fake") || strings.Contains(got, "\x1b") {
		t.Errorf("%q", got)
	}
}

// A long name is printed once per entry, not once per diagnostic.
func TestInventoryNamesEntryOnce(t *testing.T) {
	name := strings.Repeat("n", 1000)
	s := model.Summary{Index: 3, Name: name, Kind: "application", Status: model.Unsupported}
	for range 500 {
		s.Diagnostics = append(s.Diagnostics, model.Diagnostic{Code: "E_A", Severity: "error", Message: "No.", Source: "a.xml"})
	}
	r := inventory{Configurations: []model.Summary{s}, Diagnostics: []model.Diagnostic{{Code: "E_B", Severity: "error", Message: "Bad."}}}
	var out, errs bytes.Buffer
	r.print(printer{Writer: &out}, printer{Writer: &errs})
	if got := errs.String(); strings.Count(got, name) != 1 || !strings.HasPrefix(got, "[3] "+name+"  ·  Application\nE_A  No.\n  in a.xml\n") || !strings.HasSuffix(got, "\n\nE_B  Bad.\n") {
		t.Errorf("%.1200q", got)
	}
}

func TestHelpKeepsExamplesWhole(t *testing.T) {
	for _, command := range commands {
		text := commandHelp(command)
		if got := render(t, 0, func(p printer) { p.help(text) }); got != text {
			t.Errorf("changed the help of %s", command)
		}
		got := render(t, 24, func(p printer) { p.help(text) })
		examples, usage, _ := strings.Cut(text, "\n\nUsage\n")
		if !strings.HasPrefix(got, examples) || strings.Join(strings.Fields(got), " ") != strings.Join(strings.Fields(text), " ") || len(usage) > 100 && got == text {
			t.Errorf("%s\n%s", command, got)
		}
	}
}

func TestToolsText(t *testing.T) {
	got := render(t, 0, func(p printer) {
		p.tools("/p", "linux/amd64", planner.Tools{Gradle: planner.Tool{Wrapper: "/p/gradlew", Installed: "/bin/gradle"}, Maven: planner.Tool{Wrapper: "/p/mvnw", WrapperUsable: true}, JavaHomeUsable: true})
	})
	for _, line := range []string{"Java            not found", "JAVA_HOME       usable", "Gradle build    none at the project root", "Gradle          /p/gradlew wrapper, not usable",
		"                /bin/gradle on PATH", "Maven           /p/mvnw wrapper"} {
		if !strings.Contains(got, "  "+line+"\n") {
			t.Errorf("missing %q in\n%s", line, got)
		}
	}
}

func TestColorWanted(t *testing.T) {
	for _, tc := range []struct {
		term, noColor string
		want          bool
	}{{"xterm", "", true}, {"dumb", "", false}, {"xterm", "1", false}} {
		t.Setenv("TERM", tc.term)
		t.Setenv("NO_COLOR", tc.noColor)
		if got := colorWanted(); got != tc.want {
			t.Errorf("%+v => %t", tc, got)
		}
	}
	// A file is no terminal, whatever the environment says.
	t.Setenv("NO_COLOR", "")
	f, err := os.CreateTemp(t.TempDir(), "out")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if p := newPrinter(f); p.color || p.tty || p.width != 0 || p.Writer != f {
		t.Fatalf("%+v", p)
	}
}

func TestPickerStatusColor(t *testing.T) {
	r := inventory{Configurations: []model.Summary{{Name: "First", Status: model.Supported}, {Index: 1, Name: "Second unsupported", Status: model.Unsupported}}}
	t.Setenv("NO_COLOR", "")
	colored := newPicker(r, options{}).frame(80, 24)
	if !strings.Contains(colored, "\x1b[1;31munsupported ") || strings.Contains(colored, "\x1b[32msupported") {
		t.Fatalf("%q", colored)
	}
	t.Setenv("NO_COLOR", "1")
	if plain := newPicker(r, options{}).frame(80, 24); strings.Contains(plain, "\x1b[1;31m") || sgr.ReplaceAllString(plain, "") != sgr.ReplaceAllString(colored, "") {
		t.Fatalf("%q", plain)
	}
}
