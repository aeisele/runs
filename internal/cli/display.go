package cli

import (
	"fmt"
	"io"
	"maps"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"text/tabwriter"
	"unicode"

	"runs/internal/model"
)

const emptyHint = "Check .run/*.run.xml and .idea/runConfigurations/*.xml or select a project with --root. Private workspace.xml entries are excluded."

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
	case "gradle":
		return "Gradle"
	case "maven":
		return "Maven"
	default:
		return display(s.Type)
	}
}

func heading(w io.Writer, s model.Summary, status string) {
	fmt.Fprintf(w, "[%d] %s  ·  %s  ·  %s\n", s.Index, display(s.Name), kind(s), strings.ReplaceAll(status, "_", " "))
	detail(w, "Full ID", s.ID)
}

func detail(w io.Writer, label, value string) {
	fmt.Fprintf(w, "  %-15s %s\n", label, display(value))
}

func environment(w io.Writer, env model.Environment, inherit bool) {
	policy := "inherit parent"
	if !inherit {
		policy = "start empty"
	}
	if len(env) != 0 {
		policy += fmt.Sprintf(", override %q", slices.Sorted(maps.Keys(env)))
	}
	detail(w, "Environment", policy)
}

func application(w io.Writer, app *model.Application) {
	if app == nil {
		return
	}
	detail(w, "Main class", app.MainClass)
	if app.Module != "" {
		detail(w, "Module", app.Module)
	}
	detail(w, "Directory", app.WorkingDir)
	if app.Build {
		detail(w, "Before launch", "Build with Gradle")
	} else {
		detail(w, "Before launch", "Use existing outputs")
	}
	if app.JDK.Deferred {
		detail(w, "Java", "Gradle toolchain (pending)")
	} else {
		detail(w, "Java", app.JDK.Home+" ("+app.JDK.Source+")")
	}
	detail(w, "Classpath", "Pending Gradle resolution")
	environment(w, app.Env, app.InheritEnv)
	if len(app.ProgramArgs) > 0 {
		detail(w, "Arguments", fmt.Sprintf("%q", app.ProgramArgs.Redacted()))
	}
	boot := app.SpringBoot
	var generated []model.OptionSource
	if boot != nil {
		generated = boot.Generated
		detail(w, "Spring Boot", fmt.Sprintf("provided scope=%t, JMX=%t, optimization=%t", boot.IncludeProvided, boot.JMX, boot.Optimize))
	}
	for i, arg := range app.VMArgs.Redacted() {
		value := fmt.Sprintf("%q", arg)
		if len(generated) > 0 && generated[0].Index == i {
			value += "  from " + generated[0].Field
			generated = generated[1:]
		}
		detail(w, fmt.Sprintf("VM[%d]", i), value)
	}
	if len(app.Defaulted) > 0 {
		detail(w, "Defaults", strings.Join(app.Defaulted, ", "))
	}
}

func table(w io.Writer, rows []model.Summary, menu bool) {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	last := "Full ID"
	if menu {
		last = "Source"
	}
	fmt.Fprintln(t, "#\tName\tKind\tStatus\t"+last)
	for _, s := range rows {
		source := s.ID
		if menu {
			source = s.Source
		}
		status := strings.ReplaceAll(s.Status, "_", " ")
		if len(s.Diagnostics) > 0 && s.Diagnostics[0].Field != "" {
			status += " (" + s.Diagnostics[0].Field + ")"
		}
		fmt.Fprintf(t, "%d\t%s\t%s\t%s\t%s\n", s.Index, display(s.Name), kind(s), display(status), display(source))
	}
	t.Flush()
}

// Quote for POSIX shells or PowerShell. Program arguments may contain
// secrets, so never put them into a retry diagnostic.
func retryHint(o options, executable string) string {
	if o.overrides.Extra != nil {
		return "After reviewing the project, repeat the command with --trust immediately before --. Keep the original program arguments."
	}
	exe := "runs"
	base := filepath.Base(executable)
	if base == "runs" || runtime.GOOS == "windows" && strings.EqualFold(base, "runs.exe") {
		exe = executable
	}
	words := []string{exe, "run", o.target, "--trust"}
	if o.root != "" {
		words = append(words, "--root", o.root)
	}
	if o.overrides.Module != "" {
		words = append(words, "--module", o.overrides.Module)
	}
	if o.overrides.JavaHome != "" {
		words = append(words, "--java-home", o.overrides.JavaHome)
	}
	for i, word := range words {
		if display(word) != word || runtime.GOOS == "windows" && strings.ContainsAny(word, "‘’‚‛") {
			return "After reviewing the project, repeat the command with --trust."
		}
		if strings.Trim(word, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-./_:") != "" {
			escape := `'\''`
			if runtime.GOOS == "windows" {
				escape = "''"
			}
			words[i] = "'" + strings.ReplaceAll(word, "'", escape) + "'"
		}
	}
	if runtime.GOOS == "windows" && strings.HasPrefix(words[0], "'") {
		// PowerShell needs its call operator for a quoted executable path.
		words[0] = "& " + words[0]
	}
	return "After reviewing the project, retry with\n  " + strings.Join(words, " ")
}
