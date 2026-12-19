// Package cli owns the confirmation boundary and public output.
package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/aeisele/runs/internal/discovery"
	"github.com/aeisele/runs/internal/gradle"
	"github.com/aeisele/runs/internal/intellij"
	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
	"github.com/aeisele/runs/internal/process"
)

type inventory struct {
	workspace      bool
	SchemaVersion  int                `json:"schemaVersion"`
	Root           string             `json:"root"`
	Platform       string             `json:"platform,omitempty"`
	Tools          *planner.Tools     `json:"tools,omitempty"`
	Configurations []model.Summary    `json:"configurations"`
	Diagnostics    []model.Diagnostic `json:"diagnostics"`
}

func scan(root string, workspace bool) (inventory, []model.RunSpec) {
	report := inventory{SchemaVersion: 1, Root: root, Configurations: []model.Summary{}, workspace: workspace}
	home, _ := os.UserHomeDir()
	var specs []model.RunSpec
	var problems []model.Diagnostic
	report.Diagnostics = discovery.Scan(root, workspace, func(path string, data []byte) {
		items, d := intellij.Decode(root, home, path, data)
		if d != nil {
			problems = append(problems, *d)
			return
		}
		for _, s := range items {
			s.Index = len(specs)
			specs = append(specs, s)
			report.Configurations = append(report.Configurations, s.Summary)
		}
	})
	report.Diagnostics = append(report.Diagnostics, problems...)
	return report, specs
}

// offer adds the static plans to a scan, so that the picker shows runnable
// entries and blockers as run and debug would see them.
func offer(r inventory, specs []model.RunSpec, overrides planner.Overrides) choices {
	tools := planner.Inspect(r.Root)
	plans := map[string]planner.Plan{}
	plan := func(i int, action string, ignore bool) planner.Plan {
		key := fmt.Sprint(i, action, ignore)
		if p, ok := plans[key]; ok {
			return p
		}
		overrides := overrides
		overrides.IgnoreUnsupported = ignore
		if action != "debug" {
			overrides.Debug = nil
		} else if overrides.Debug == nil {
			overrides.Debug = planner.NewDebug(0, false)
		}
		plans[key] = planner.New(specs[i], tools, overrides)
		return plans[key]
	}
	return choices{inventory: r, specs: specs, plan: plan}
}

// version reports what the go command stamped from the Git tag or commit.
func version() string {
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" {
		return info.Main.Version
	}
	return "(devel)"
}

// stopSignals end the picker, the question and a launch like an interrupt.
// SIGHUP stays ignored if runs was started that way, as by nohup. Decide once
// and early: Go no longer reports a signal as ignored after listening for it.
var stopSignals = func() []os.Signal {
	if signal.Ignored(syscall.SIGHUP) {
		return []os.Signal{syscall.SIGTERM}
	}
	return []os.Signal{syscall.SIGTERM, syscall.SIGHUP}
}()

func Main(ctx context.Context, args []string, stdin io.Reader, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "__complete" {
		complete(out, args[1:])
		return 0
	}
	// Child processes inherit the streams themselves, never a printer.
	text, notes := newPrinter(out), newPrinter(stderr)
	o, err := parse(args)
	emit := func(value any, code int) int {
		if err := json.NewEncoder(out).Encode(value); err != nil {
			return 1
		}
		return code
	}
	fail := func(code int, ds ...model.Diagnostic) int {
		if o.json {
			return emit(struct {
				SchemaVersion int                `json:"schemaVersion"`
				Diagnostics   []model.Diagnostic `json:"diagnostics"`
			}{1, ds}, code)
		}
		notes.diagnostics(ds)
		return code
	}
	if err != nil {
		return fail(2, model.Error("E_USAGE", err.Error(), usageHint(o.command)))
	}
	if o.help || o.command == "--version" {
		help := commandHelp(o.command)
		if o.command == "--version" {
			help = "runs " + version() + "\n"
		}
		if o.json {
			return emit(map[string]any{"schemaVersion": 1, "text": help}, 0)
		}
		text.help(help)
		return 0
	}
	if o.command == "completion" {
		fmt.Fprint(out, completionScripts[o.target])
		return 0
	}
	pick := o.target == "" && (o.command == "" || o.command == "show" || o.command == "run" || o.command == "debug")
	needSelector := func() int {
		message := "Specify a command."
		if o.command != "" {
			message = missingSelector(o.command)
		}
		return fail(2, model.Error("E_USAGE", message, usageHint(o.command)))
	}
	// The picker needs all three streams on a terminal that can draw a screen.
	interactive := !o.batch && !o.json && terminal(stdin) && terminal(out) && terminal(stderr) && os.Getenv("TERM") != "dumb"
	if pick && !interactive {
		return needSelector()
	}

	locate := func(workspace bool) (string, *model.Diagnostic) {
		root, err := discovery.Root(".", o.root, workspace)
		if pick && errors.Is(err, discovery.ErrNoMarker) {
			// The private file is a marker too, but must not be probed
			// before the user asks for it. Offer an empty picker here.
			root, err = filepath.Abs(".")
		}
		if err != nil {
			d := model.Error("E_ROOT_NOT_FOUND", "No accessible project root.", "Specify --root with a project directory.")
			return "", &d
		}
		return root, nil
	}
	root, d := locate(o.workspace)
	if d != nil {
		return fail(1, *d)
	}
	report, specs := scan(root, o.workspace)
	if o.command == "list" || o.command == "doctor" {
		if o.command == "doctor" {
			report.Platform = runtime.GOOS + "/" + runtime.GOARCH
			tools := planner.Inspect(root)
			report.Tools = &tools
		}
		if o.json {
			return emit(report, 0)
		}
		report.print(text, notes)
		return 0
	}

	if pick {
		term := openScreen(stdin.(*os.File), stderr.(*os.File))
		if term == nil {
			notes.diagnostics(report.Diagnostics)
			return needSelector()
		}
		p := pickConfiguration(ctx, term, stderr, offer(report, specs, o.overrides), o, func(workspace bool) (choices, *model.Diagnostic) {
			root, d := locate(workspace)
			if d != nil {
				return choices{}, d
			}
			r, specs := scan(root, workspace)
			return offer(r, specs, o.overrides), nil
		})
		// The picker hides the normal screen and can replace the scan. The
		// terminal can have a new size.
		report, specs, root = p.inventory, p.specs, p.Root
		text, notes = newPrinter(out), newPrinter(stderr)
		notes.diagnostics(report.Diagnostics)
		if !p.accepted {
			if len(specs) == 0 {
				return fail(3, model.Error("E_CONFIG_NOT_FOUND", report.emptyMessage(), emptyHint))
			}
			return 0
		}
		o.command, o.target = p.action(), strconv.Itoa(p.rows[p.cursor].Index)
		o.workspace, o.overrides.IgnoreUnsupported = p.workspace, p.ignore
		if o.command == "debug" && o.overrides.Debug == nil {
			o.overrides.Debug = planner.NewDebug(0, false)
		}
	}
	spec, d := discovery.Lookup(specs, o.target)
	if d != nil {
		return fail(3, append([]model.Diagnostic{*d}, report.Diagnostics...)...)
	}
	tools := planner.Inspect(root)
	if o.command == "show" {
		// show describes the launch without launch options.
		plan := planner.New(spec, tools, planner.Overrides{})
		launch := struct {
			Blocked     bool               `json:"blocked"`
			Steps       []planner.Step     `json:"steps"`
			Diagnostics []model.Diagnostic `json:"diagnostics"`
		}{plan.Blocked, plan.Steps, append([]model.Diagnostic{}, plan.Diagnostics[len(spec.Diagnostics):]...)}
		if o.json {
			return emit(struct {
				SchemaVersion int `json:"schemaVersion"`
				model.RunSpec
				Launch any `json:"launch"`
			}{1, spec, launch}, 0)
		}
		text.configuration(spec)
		fmt.Fprintln(text)
		if plan.Blocked {
			fmt.Fprintln(text, text.style(red, "Running it is blocked.")+" See the diagnostics.")
		} else {
			fmt.Fprintln(text, text.style(bold, "Running it starts"))
			launchSteps(text, plan)
			launchNotes(text, plan)
		}
		if len(plan.Diagnostics) > 0 {
			gap(text, notes)
			notes.diagnostics(plan.Diagnostics)
		}
		return 0
	}

	plan := planner.New(spec, tools, o.overrides)
	if plan.ExitCode == 2 {
		return fail(2, plan.Diagnostics...)
	}
	if plan.Blocked {
		return fail(plan.ExitCode, plan.Diagnostics...)
	}
	// All process creation, including the project graph query, is below
	// the confirmation. Without --batch a terminal must be able to answer.
	var ask func(context.Context, string) bool
	if !o.batch {
		if ask = prompter(stdin, stderr); ask == nil {
			message := fmt.Sprintf("Cannot ask before running [%d] %q because stdin or stderr is not a terminal.", spec.Index, spec.Name)
			return fail(2, model.Error("E_CONFIRMATION_REQUIRED", message, "Repeat the command with --batch before any -- to start without asking."))
		}
	}
	verb := "Run"
	if o.command == "debug" {
		verb = "Debug"
	}
	var summary bytes.Buffer
	if o.batch && o.quiet {
		notes.to(&summary).diagnostics(dropped(plan))
	} else {
		launchSummary(notes.to(&summary), verb, spec.Summary, plan)
	}
	// Never ask about a summary the user could not see.
	if _, err := notes.Write(summary.Bytes()); err != nil && ask != nil {
		return 1
	}
	// SIGTERM and the SIGHUP of a closing terminal would end runs alone and
	// can leave the child behind. Stop the child as on an interrupt. Windows
	// ends console processes itself and Go reports a closing console as
	// SIGTERM: handling it would kill a JVM that is already shutting down.
	// Listen before asking, so that no signal is lost after the answer.
	if runtime.GOOS != "windows" {
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, stopSignals...)
		defer stop()
	}
	if ask != nil && (!ask(ctx, verb+"? [Y/n] ") || ctx.Err() != nil) {
		untilSignal(ctx, func() { fmt.Fprintln(stderr, "Cancelled. Nothing was started.") })
		return 1
	}
	failNow := fail
	fail = func(code int, ds ...model.Diagnostic) int {
		untilSignal(ctx, func() { failNow(code, ds...) })
		return code
	}
	if plan.Invocation != nil {
		code, d := process.Run(ctx, *plan.Invocation, stdin, out, stderr)
		if d != nil {
			return fail(code, *d)
		}
		return code
	}
	rt, d := gradle.Resolve(ctx, plan, stderr)
	if d != nil {
		if strings.HasPrefix(d.Code, "E_UNSUPPORTED_") {
			return fail(4, *d)
		}
		return fail(5, *d)
	}
	untilSignal(ctx, func() {
		for _, field := range rt.Ignored {
			fmt.Fprintf(notes, "%s  Compile-only dependencies stay off the runtime classpath.\n", notes.style(yellow, "Ignoring ["+display(field)+"]"))
		}
	})
	var code int
	if plan.JUnit != nil {
		code, d = process.LaunchJUnit(ctx, rt, *plan.App, *plan.JUnit, stdin, out, stderr)
	} else {
		code, d = process.Launch(ctx, rt, *plan.App, stdin, out, stderr)
	}
	if d != nil {
		return fail(code, *d)
	}
	return code
}

// untilSignal waits for write, but only one more second once ctx is done.
// Signals no longer end runs by themselves at that point, so a reader that
// stopped reading must not keep it from exiting.
func untilSignal(ctx context.Context, write func()) {
	done := make(chan struct{})
	go func() {
		defer close(done)
		write()
	}()
	select {
	case <-done:
		return
	case <-ctx.Done():
	}
	select {
	case <-done:
	case <-time.After(time.Second):
	}
}

func (r inventory) emptyMessage() string {
	kind := "shared"
	if r.workspace {
		kind = "shared or private"
	}
	return fmt.Sprintf("No %s configurations found in %s.", kind, display(r.Root))
}

func (r inventory) print(out, stderr printer) {
	if t := r.Tools; t != nil {
		out.tools(r.Root, r.Platform, *t)
		fmt.Fprintln(out)
	}
	if len(r.Configurations) == 0 {
		fmt.Fprintln(out, r.emptyMessage())
		fmt.Fprintln(out, out.wrap(prose(emptyHint), 0, 0, ""))
	} else {
		out.table(r.Configurations)
		suffix := ""
		if r.workspace {
			suffix = " --workspace"
		}
		hint := fmt.Sprintf("Try runs show 0%s or runs run 0%s. Numbers may change. Use full IDs in scripts.", suffix, suffix)
		fmt.Fprintf(out, "\n%s\n", out.style(dim, out.wrap(prose(hint), 0, 0, "")))
		if slices.ContainsFunc(r.Configurations, func(s model.Summary) bool { return statusText(s) == "ignorable" }) {
			hint = "Ignorable entries launch with --ignore-unsupported, without their unsupported settings."
			fmt.Fprintln(out, out.style(dim, out.wrap(prose(hint), 0, 0, "")))
		}
	}
	// One file can hold many entries, so name the entry above its blockers.
	// Repeating the name for each of them could multiply a large file.
	groups := 0
	group := func() {
		if groups++; groups == 1 {
			gap(out, stderr)
		} else {
			fmt.Fprintln(stderr)
		}
	}
	for _, s := range r.Configurations {
		if len(s.Diagnostics) > 0 {
			group()
			stderr.heading("", s)
			stderr.diagnostics(s.Diagnostics)
		}
	}
	if len(r.Diagnostics) > 0 {
		group()
		stderr.diagnostics(r.Diagnostics)
	}
}
