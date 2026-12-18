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
func launchSummary(w printer, verb string, s model.Summary, p planner.Plan) {
	rest := []string{w.style(dim, display(s.ID))}
	if s.Workspace != "" {
		rest = append(rest, "private, "+s.Workspace)
	}
	w.heading(verb, s, rest...)
	launchSteps(w, p)
	launchNotes(w, p)
	if ds := dropped(p); len(ds) > 0 {
		fmt.Fprintln(w)
		w.diagnostics(ds)
	}
	fmt.Fprintln(w)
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

func launchSteps(w printer, p planner.Plan) {
	if b := p.Invocation; b != nil {
		title := "Gradle runs the tasks"
		if len(p.Steps) > 0 && p.Steps[0].Kind == "invoke_maven" {
			title = "Maven runs the goals"
		}
		words := append(executable(b.Executable), quoteArgs(b.Args.Redacted())...)
		step(w, 1, title, words, b.WorkingDir, environmentText(b.Env, b.InheritEnv))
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
	step(w, 1, title, executable(p.Gradle), p.Root, "inherited", "with a temporary init script, run twice")

	java := "<java selected by Gradle>"
	if p.Java != "" {
		java = quoteArg(p.Java)
	}
	words := append([]string{java}, quoteArgs(app.VMArgs.Redacted())...)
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
		words = append(words, quoteArgs(app.ProgramArgs.Redacted())...)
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
	step(w, 2, title, words, app.WorkingDir, environmentText(app.Env, app.InheritEnv), notes...)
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

// step prints one process. A command broken over several lines carries the
// shell's continuation mark, so that no part of it looks complete.
func step(w printer, n int, title string, command []string, dir, env string, notes ...string) {
	fmt.Fprintf(w, "\n  %d. %s\n", n, w.style(bold, w.wrap(prose(display(title)), 5, 5, "")))
	more := ` \`
	if runtime.GOOS == "windows" {
		more = " `"
	}
	w.row(5, "Command", w.style(cyan, w.wrap(command, valueColumn, valueColumn, more)))
	for _, note := range notes {
		w.row(5, "", w.style(dim, note))
	}
	w.row(5, "Directory", display(dir))
	w.row(5, "Environment", w.wrap(prose(env), valueColumn, valueColumn, ""))
}

func launchNotes(w printer, p planner.Plan) {
	var notes []string
	attach := ""
	if p.Wrapper {
		notes = append(notes, "The repository wrapper may download its declared build tool distribution.")
	}
	if p.App != nil && slices.Contains(p.App.Defaulted, "buildBeforeLaunch") {
		notes = append(notes, "No before-launch list is configured. runs builds as IntelliJ's Make default does.")
	}
	if d := p.Debug; d != nil {
		if d.Suspend {
			notes = append(notes, "The JVM waits for a debugger before running any code.")
		}
		// jdb -attach means shared memory on Windows. Name the socket connector.
		host, port, _ := strings.Cut(d.Address, ":")
		attach = fmt.Sprintf("jdb -connect com.sun.jdi.SocketAttach:hostname=%s,port=%s", host, port)
		notes = append(notes, "Attach a debugger, for example with")
	}
	if len(notes) > 0 {
		fmt.Fprintln(w)
	}
	for _, note := range notes {
		fmt.Fprintln(w, "  "+w.wrap(prose(note), 2, 4, ""))
	}
	// Keep the command on one line, so that it can be copied.
	if attach != "" {
		fmt.Fprintln(w, "    "+w.style(cyan, attach))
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

func quoteArgs(args []string) []string {
	words := make([]string, len(args))
	for i, arg := range args {
		words[i] = quoteArg(arg)
	}
	return words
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
		p := newPrinter(out)
		return confirm(ctx, p, p.style(bold, question), func() *screen { return openKeys(in, true) })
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
