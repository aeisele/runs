package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"
	"unicode"

	"github.com/aeisele/runs/internal/model"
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

func heading(w io.Writer, s model.Summary, status string) {
	fmt.Fprintf(w, "[%d] %s  ·  %s  ·  %s\n", s.Index, display(s.Name), kind(s), strings.ReplaceAll(status, "_", " "))
	detail(w, "Full ID", s.ID)
	if s.JUnit != nil {
		detail(w, "JUnit "+s.JUnit.Selector, s.JUnit.Target())
	}
	if s.Workspace != "" {
		detail(w, "Workspace", "private, "+s.Workspace)
	}
}

func detail(w io.Writer, label, value string) {
	fmt.Fprintf(w, "  %-15s %s\n", label, display(value))
}

func environment(w io.Writer, env model.Environment, inherit bool) {
	detail(w, "Environment", environmentText(env, inherit))
}

func application(w io.Writer, app *model.Application) {
	if app == nil {
		return
	}
	if app.MainClass != "" {
		detail(w, "Main class", app.MainClass)
	}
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
		detail(w, "Spring Boot", fmt.Sprintf("provided scope=%t", boot.IncludeProvided))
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

func table(w io.Writer, rows []model.Summary) {
	t := tabwriter.NewWriter(w, 0, 0, 2, ' ', 0)
	fmt.Fprintln(t, "#\tName\tKind\tStatus\tFull ID")
	for _, s := range rows {
		source := s.ID
		status := statusText(s)
		if s.Workspace != "" {
			source += " (private, " + s.Workspace + ")"
		}
		if s.JUnit != nil {
			source += "  " + s.JUnit.Target()
			if s.JUnit.Module != "" {
				source += "  [" + s.JUnit.Module + "]"
			}
		}
		if len(s.Diagnostics) > 0 && s.Diagnostics[0].Field != "" {
			status += " (" + s.Diagnostics[0].Field + ")"
		}
		fmt.Fprintf(t, "%d\t%s\t%s\t%s\t%s\n", s.Index, display(s.Name), kind(s), display(status), display(source))
	}
	t.Flush()
}
