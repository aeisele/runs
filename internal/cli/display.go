package cli

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"unicode"

	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

const emptyHint = "Check .run/*.run.xml and .idea/runConfigurations/*.xml or select a project with --root. Use --workspace for private configurations."

// Keep untrusted names, paths and diagnostics on one line in the terminal.
func display(s string) string {
	if strings.IndexFunc(s, func(r rune) bool { return !unicode.IsPrint(r) }) >= 0 {
		return fmt.Sprintf("%q", s)
	}
	return s
}

func kind(s model.Summary) string {
	switch s.Kind {
	case "application":
		return "Application"
	case "spring_boot":
		return "Spring Boot"
	case "junit":
		return "JUnit"
	case "gradle":
		return "Gradle"
	case "maven":
		return "Maven"
	default:
		return display(s.Type)
	}
}

// statusText shows "ignorable" for configurations that --ignore-unsupported
// can launch. JSON keeps the unsupported status with ignorable diagnostics.
func statusText(s model.Summary) string {
	if s.Status == model.Unsupported && model.Ignorable(s.Diagnostics) {
		return "ignorable"
	}
	return strings.ReplaceAll(s.Status, "_", " ")
}

// statusStyle leaves needs resolution plain. It is the normal state of an
// entry that Gradle completes during the launch.
func statusStyle(s model.Summary) string {
	switch s.Status {
	case model.Supported:
		return green
	case model.Unsupported, model.Invalid:
		if statusText(s) == "ignorable" {
			return yellow
		}
		return red
	}
	return ""
}

// heading names an entry. verb is empty except in a launch summary.
func (p printer) heading(verb string, s model.Summary, rest ...string) {
	line := p.style(cyan, fmt.Sprintf("[%d]", s.Index)) + " " + p.style(bold, display(s.Name))
	if verb != "" {
		line = p.style(bold, verb) + " " + line
	}
	fmt.Fprintln(p, strings.Join(append([]string{line, kind(s)}, rest...), "  ·  "))
}

func (p printer) detail(label, value string) {
	p.row(2, display(label), display(value))
}

// list prints a value with several parts and wraps it between them.
func (p printer) list(label string, words []string) {
	p.row(2, label, p.wrap(words, valueColumn, valueColumn, ""))
}

func (p printer) environment(env model.Environment, inherit bool) {
	p.list("Environment", prose(environmentText(env, inherit)))
}

func (p printer) configuration(spec model.RunSpec) {
	s := spec.Summary
	p.heading("", s, p.style(statusStyle(s), statusText(s)))
	p.detail("Full ID", s.ID)
	if s.JUnit != nil {
		p.detail("JUnit "+s.JUnit.Selector, s.JUnit.Target())
	}
	if s.Workspace != "" {
		p.detail("Workspace", "private, "+s.Workspace)
	}
	if b := spec.Build; b != nil {
		p.list("Arguments", quoteArgs(b.Args().Redacted()))
		p.detail("Directory", b.WorkingDir)
		p.environment(b.Env, b.InheritEnv)
	}
	p.application(spec.Application)
}

func (p printer) application(app *model.Application) {
	if app == nil {
		return
	}
	if app.MainClass != "" {
		p.detail("Main class", app.MainClass)
	}
	if app.Module != "" {
		p.detail("Module", app.Module)
	}
	p.detail("Directory", app.WorkingDir)
	if app.Build {
		p.detail("Before launch", "Build with Gradle")
	} else {
		p.detail("Before launch", "Use existing outputs")
	}
	if app.JDK.Deferred {
		p.detail("Java", "Gradle toolchain (pending)")
	} else {
		p.detail("Java", app.JDK.Home+" ("+app.JDK.Source+")")
	}
	p.detail("Classpath", "Pending Gradle resolution")
	p.environment(app.Env, app.InheritEnv)
	if len(app.ProgramArgs) > 0 {
		p.list("Arguments", quoteArgs(app.ProgramArgs.Redacted()))
	}
	boot := app.SpringBoot
	var generated []model.OptionSource
	if boot != nil {
		generated = boot.Generated
		scope := "left out"
		if boot.IncludeProvided {
			scope = "included"
		}
		p.detail("Provided scope", scope)
	}
	label := "VM options"
	for i, arg := range app.VMArgs.Redacted() {
		value := quoteArg(arg)
		if len(generated) > 0 && generated[0].Index == i {
			value += p.style(dim, " from "+display(generated[0].Field))
			generated = generated[1:]
		}
		p.row(2, label, value)
		label = ""
	}
	if len(app.Defaulted) > 0 {
		p.list("Defaults", prose(strings.Join(app.Defaulted, ", ")))
	}
}

// table prints labelled columns. If they do not fit the terminal, the full
// ID and the details move below each name, to separate lines if necessary.
func (p printer) table(configurations []model.Summary) {
	const id = 4
	rows := [][]string{{"#", "Name", "Kind", "Status", "Full ID", ""}}
	for _, s := range configurations {
		status := statusText(s)
		if len(s.Diagnostics) > 0 && s.Diagnostics[0].Field != "" {
			status += " (" + s.Diagnostics[0].Field + ")"
		}
		var details []string
		if s.Workspace != "" {
			details = append(details, "private, "+s.Workspace)
		}
		if s.JUnit != nil {
			if target := s.JUnit.Target(); target != "" {
				details = append(details, target)
			}
			if s.JUnit.Module != "" {
				details = append(details, "["+s.JUnit.Module+"]")
			}
		}
		if len(details) > 0 {
			rows[0][id+1] = "Details"
		}
		rows = append(rows, []string{strconv.Itoa(s.Index), display(s.Name), kind(s), display(status), display(s.ID), display(strings.Join(details, "  "))})
	}
	// A longer cell shifts only its own row. Padding every other row to it
	// could multiply the size of a hostile file.
	const widest = 60
	start := make([]int, len(rows[0])+1)
	for i := range rows[0] {
		size := 0
		for _, row := range rows {
			size = max(size, cells(row[i]))
		}
		start[i+1] = start[i] + min(size, widest) + 2
	}
	below := make([]bool, len(rows[0]))
	// walk passes each cell and the padding before it to put. It returns
	// the width of the longest line.
	walk := func(row []string, put func(i, pad int)) int {
		column, longest := 0, 0
		for i, text := range row {
			if text == "" {
				continue
			}
			if below[i] {
				column = 0
			}
			pad := start[i] - column
			if column > 0 {
				pad = max(pad, 2)
			}
			put(i, pad)
			column += pad + cells(text)
			longest = max(longest, column)
		}
		return longest
	}
	for i := id; i <= id+1; i++ {
		if p.width > 0 && slices.ContainsFunc(rows, func(row []string) bool { return walk(row, func(int, int) {}) >= p.width }) {
			below[i] = true
			shift := start[i] - start[1]
			for j := i; j < len(start); j++ {
				start[j] -= shift
			}
		}
	}
	for r, row := range rows {
		styles := []string{dim, dim, dim, dim, dim, dim}
		if r > 0 {
			styles = []string{cyan, bold, "", statusStyle(configurations[r-1]), dim, ""}
		}
		walk(row, func(i, pad int) {
			if below[i] {
				fmt.Fprintln(p)
			}
			fmt.Fprint(p, strings.Repeat(" ", pad), p.style(styles[i], row[i]))
		})
		fmt.Fprintln(p)
	}
}

func (p printer) tools(root, platform string, t planner.Tools) {
	missing := p.style(dim, "not found")
	p.detail("Project", root)
	p.detail("Platform", platform)
	java, home := missing, p.style(dim, "not usable")
	if t.JavaOnPath != "" {
		java = display(t.JavaOnPath) + " on PATH"
	}
	if t.JavaHomeUsable {
		home = "usable"
	}
	p.row(2, "Java", java)
	p.row(2, "JAVA_HOME", home)
	build := p.style(dim, "none at the project root")
	if t.GradleProject {
		build = "found at the project root"
	}
	p.row(2, "Gradle build", build)
	for _, tool := range []struct {
		name string
		planner.Tool
	}{{"Gradle", t.Gradle}, {"Maven", t.Maven}} {
		var found []string
		if tool.Wrapper != "" {
			state := "wrapper"
			if !tool.WrapperUsable {
				state = p.style(yellow, "wrapper, not usable")
			}
			found = append(found, display(tool.Wrapper)+" "+state)
		}
		if tool.Installed != "" {
			found = append(found, display(tool.Installed)+" on PATH")
		}
		if len(found) == 0 {
			found = append(found, missing)
		}
		label := tool.name
		for _, text := range found {
			p.row(2, label, text)
			label = ""
		}
	}
}

// diagnostics prints the code and message first, then the location and what
// to do. Dropped settings need no hint.
func (p printer) diagnostics(ds []model.Diagnostic) {
	for _, d := range ds {
		ignored := d.Severity == "warning"
		code, style := d.Code, red
		if ignored {
			code, style = "Ignoring "+d.Code, yellow
		}
		fmt.Fprintf(p, "%s  %s\n", p.style(style, code), p.wrap(prose(d.Message), cells(code)+2, 2, ""))
		location := display(d.Source)
		if d.Field != "" {
			location = strings.TrimSpace(location + " [" + display(d.Field) + "]")
		}
		if location != "" {
			fmt.Fprintln(p, "  "+p.style(dim, "in "+location))
		}
		if d.Hint != "" && !ignored {
			for _, line := range strings.Split(d.Hint, "\n") {
				fmt.Fprintln(p, "  "+p.wrap(prose(line), 2, 4, ""))
			}
		}
		if len(d.Candidates) > 0 {
			words := slices.Clone(d.Candidates)
			for i := range words {
				words[i] = display(words[i])
				if i < len(words)-1 {
					words[i] += ","
				}
			}
			fmt.Fprintln(p, "  "+p.wrap(words, 2, 2, ""))
		}
	}
}

// help emphasizes commands. It wraps only the usage line. Examples stay on
// one line, so that they can be copied.
func (p printer) help(text string) {
	lines := strings.Split(text, "\n")
	for i, line := range lines {
		if line == "Usage" {
			lines[i] = p.style(bold, line)
		} else if strings.HasPrefix(line, "  runs ") {
			command, rest, described := strings.Cut(line[2:], "   ")
			if described {
				rest = "   " + rest
			} else if lines[i-1] == p.style(bold, "Usage") {
				command = p.wrap(prose(command), 2, 6, "")
			}
			lines[i] = "  " + p.style(cyan, command) + rest
		}
	}
	fmt.Fprint(p, strings.Join(lines, "\n"))
}
