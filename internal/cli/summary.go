package cli

import (
	"context"
	"fmt"
	"io"
	"maps"
	"os"
	"os/signal"
	"runtime"
	"slices"
	"strings"
	"syscall"
	"unicode"

	"github.com/aeisele/runs/internal/command"
	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

// launchSummary describes every process a launch starts. run and debug print
// it before asking, and show prints the same steps.
func launchSummary(w io.Writer, verb string, s model.Summary, p planner.Plan) {
	heading := fmt.Sprintf("%s [%d] %s  ·  %s  ·  %s", verb, s.Index, display(s.Name), kind(s), display(s.ID))
	if s.Workspace != "" {
		heading += "  ·  private, " + s.Workspace
	}
	fmt.Fprintln(w, heading)
	launchSteps(w, p)
	launchNotes(w, p)
	diagnostics(w, dropped(p))
}

// dropped lists the settings --ignore-unsupported removes. They are reported
// even when --quiet hides the summary.
func dropped(p planner.Plan) []model.Diagnostic {
	var ds []model.Diagnostic
	for _, d := range p.Diagnostics {
		if d.Severity == "warning" {
			ds = append(ds, d)
		}
	}
	return ds
}

func launchSteps(w io.Writer, p planner.Plan) {
	if b := p.Invocation; b != nil {
		title := "Gradle runs the tasks"
		if len(p.Steps) > 0 && p.Steps[0].Kind == "invoke_maven" {
			title = "Maven runs the goals"
		}
		words := executable(b.Executable)
		for _, arg := range b.Args.Redacted() {
			words = append(words, quoteArg(arg))
		}
		step(w, 1, title, strings.Join(words, " "), b.WorkingDir, environmentText(b.Env, b.InheritEnv))
		return
	}
	app := p.App
	if app == nil {
		return
	}
	scope := "main"
	if p.JUnit != nil {
		scope = "test"
	}
	project := "the only project with a " + scope + " source set"
	switch {
	case p.ProjectPath != "":
		project = "project " + p.ProjectPath
	case app.Module != "":
		project = "the project of module " + app.Module
	}
	parts := []string{"Gradle finds " + project}
	if app.Build {
		parts = append(parts, "builds its "+scope+" classes")
	}
	parts = append(parts, "resolves the "+scope+" runtime classpath")
	if p.Java == "" {
		parts = append(parts, "selects Java")
	}
	title := strings.Join(parts[:len(parts)-1], ", ") + " and " + parts[len(parts)-1]
	gradle := strings.Join(executable(p.Gradle), " ") + "  (with a temporary init script, run twice)"
	step(w, 1, display(title), gradle, p.Root, "inherited")

	java := "<java selected by Gradle>"
	if p.Java != "" {
		java = quoteArg(p.Java)
	}
	words := []string{java}
	for _, arg := range app.VMArgs.Redacted() {
		words = append(words, quoteArg(arg))
	}
	words = append(words, "-cp", "<"+scope+" runtime classpath>")
	if t := p.JUnit; t != nil {
		title = "Java runs the JUnit " + t.Selector + " " + t.Target()
		words = append(words, "<temporary RunsJUnit.java>", quoteArg(t.Class))
		if t.Selector == "method" {
			words = append(words, quoteArg(t.Method))
		}
	} else {
		title = "Java starts " + app.MainClass
		words = append(words, quoteArg(app.MainClass))
		for _, arg := range app.ProgramArgs.Redacted() {
			words = append(words, quoteArg(arg))
		}
	}
	if d := p.Debug; d != nil {
		title += " with a debugger port on " + d.Address
	}
	// Name the setting behind each JVM option generated from Spring Boot
	// fields. Indices refer to the VM arguments, which debug only extends.
	var notes []string
	if boot := app.SpringBoot; boot != nil {
		vm := app.VMArgs.Redacted()
		for _, g := range boot.Generated {
			if g.Index < len(vm) {
				notes = append(notes, quoteArg(vm[g.Index])+" from "+display(g.Field))
			}
		}
	}
	step(w, 2, display(title), strings.Join(words, " "), app.WorkingDir, environmentText(app.Env, app.InheritEnv), notes...)
}

// executable shows the program that starts first: cmd.exe for a Windows
// batch wrapper, then the wrapper itself.
func executable(exe string) []string {
	var words []string
	for _, word := range append(command.Interpreter(exe), exe) {
		words = append(words, quoteArg(word))
	}
	return words
}

func step(w io.Writer, n int, title, command, dir, env string, notes ...string) {
	fmt.Fprintf(w, "  %d. %s\n", n, title)
	fmt.Fprintf(w, "     %s\n", command)
	for _, note := range notes {
		fmt.Fprintf(w, "     %s\n", note)
	}
	fmt.Fprintf(w, "     in %s\n", display(dir))
	fmt.Fprintf(w, "     environment %s\n", env)
}

func launchNotes(w io.Writer, p planner.Plan) {
	if p.Wrapper {
		fmt.Fprintln(w, "  The repository wrapper may download its declared build tool distribution.")
	}
	if p.App != nil && slices.Contains(p.App.Defaulted, "buildBeforeLaunch") {
		fmt.Fprintln(w, "  No before-launch list is configured. runs builds as IntelliJ's Make default does.")
	}
	if d := p.Debug; d != nil {
		if d.Suspend {
			fmt.Fprintln(w, "  The JVM waits for a debugger before running any code.")
		}
		// jdb -attach means shared memory on Windows. Name the socket connector.
		host, port, _ := strings.Cut(d.Address, ":")
		fmt.Fprintf(w, "  Attach for example with jdb -connect com.sun.jdi.SocketAttach:hostname=%s,port=%s\n", host, port)
	}
}

// environmentText names overridden variables but never their values.
func environmentText(env model.Environment, inherit bool) string {
	text := "inherited"
	if !inherit {
		text = "empty"
	}
	if len(env) > 0 {
		var names []string
		for _, name := range slices.Sorted(maps.Keys(env)) {
			names = append(names, display(name))
		}
		text += ", sets " + strings.Join(names, ", ")
	}
	return text
}

// quoteArg quotes an argument for reading. Arguments are always passed to
// the process as an array, never through a shell.
func quoteArg(s string) string {
	if display(s) != s {
		return display(s)
	}
	plain := s != "" && strings.IndexFunc(s, func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !strings.ContainsRune("-./_:=,+@%", r) &&
			!(r == '\\' && runtime.GOOS == "windows")
	}) < 0
	if plain {
		return s
	}
	escape := `'\''`
	if runtime.GOOS == "windows" {
		escape = "''"
	}
	return "'" + strings.ReplaceAll(s, "'", escape) + "'"
}

// prompter returns nil when stdin and stderr cannot confirm a launch.
// Tests replace it to script an answer.
var prompter = func(stdin io.Reader, stderr io.Writer) func(context.Context, string) bool {
	in, ok := stdin.(*os.File)
	out, ok2 := stderr.(*os.File)
	if !ok || !ok2 || !terminal(in) || !terminal(out) {
		return nil
	}
	return func(ctx context.Context, question string) bool {
		return confirm(ctx, out, question, func() *screen { return openKeys(in, true) })
	}
}

// confirm reads a single key in raw mode, so the child receives all later
// input. A question that cannot be shown is never answered. Opening the
// keys discards input only after the question was written, even if that
// write blocked: keys typed before it appeared do not answer it.
func confirm(ctx context.Context, out io.Writer, question string, open func() *screen) bool {
	ctx, stop := signal.NotifyContext(ctx, syscall.SIGTERM, syscall.SIGHUP)
	defer stop()
	if _, err := fmt.Fprint(out, question); err != nil {
		return false
	}
	term := open()
	if term == nil {
		fmt.Fprintln(out, "\nCannot read a key from this terminal. Use --batch to start without asking.")
		return false
	}
	defer term.restore()
	return decide(ctx, out, term.key)
}

// decide waits for the first key. Only Enter and y continue. Every other
// key, including unknown escape sequences, cancels.
func decide(ctx context.Context, out io.Writer, key func() (string, error)) bool {
	for ctx.Err() == nil {
		k, err := key()
		// A signal during the read cancels even a following y.
		if err != nil || ctx.Err() != nil {
			break
		}
		switch k {
		case "":
			continue
		case "\r", "\n", "y", "Y":
			_, err := fmt.Fprintln(out, "yes")
			return err == nil
		}
		fmt.Fprintln(out, "no")
		return false
	}
	fmt.Fprintln(out)
	return false
}
