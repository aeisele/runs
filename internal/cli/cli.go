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
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"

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

func Main(ctx context.Context, args []string, stdin io.Reader, out, stderr io.Writer) int {
	if len(args) > 0 && args[0] == "__complete" {
		complete(out, args[1:])
		return 0
	}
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
		diagnostics(stderr, ds)
		return code
	}
	if err != nil {
		return fail(2, model.Error("E_USAGE", err.Error(), usageHint(o.command)))
	}
	if o.help || o.command == "--version" {
		text := commandHelp(o.command)
		if o.command == "--version" {
			text = "runs " + version() + "\n"
		}
		if o.json {
			return emit(map[string]any{"schemaVersion": 1, "text": text}, 0)
		}
		fmt.Fprint(out, text)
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
		report.print(out, stderr)
		return 0
	}

	if pick {
		term := openScreen(stdin.(*os.File), stderr.(*os.File))
		if term == nil {
			diagnostics(stderr, report.Diagnostics)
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
		// The picker hides the normal screen and can replace the scan.
		report, specs, root = p.inventory, p.specs, p.Root
		diagnostics(stderr, report.Diagnostics)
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
		heading(out, spec.Summary, statusText(spec.Summary))
		application(out, spec.Application)
		if b := spec.Build; b != nil {
			detail(out, "Arguments", fmt.Sprintf("%q", b.Args().Redacted()))
			detail(out, "Directory", b.WorkingDir)
			environment(out, b.Env, b.InheritEnv)
		}
		fmt.Fprintln(out)
		if plan.Blocked {
			fmt.Fprintln(out, "Running it is blocked. See the diagnostics.")
		} else {
			fmt.Fprintln(out, "Running it starts")
			launchSteps(out, plan)
			launchNotes(out, plan)
		}
		diagnostics(stderr, plan.Diagnostics)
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
		diagnostics(&summary, dropped(plan))
	} else {
		launchSummary(&summary, verb, spec.Summary, plan)
	}
	// Never ask about a summary the user could not see.
	if _, err := stderr.Write(summary.Bytes()); err != nil && ask != nil {
		return 1
	}
	if ask != nil && !ask(ctx, verb+"? [Y/n] ") {
		fmt.Fprintln(stderr, "Cancelled. Nothing was started.")
		return 1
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
	for _, field := range rt.Ignored {
		fmt.Fprintf(stderr, "Ignoring [%s]  Compile-only dependencies stay off the runtime classpath.\n", display(field))
	}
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

func diagnostics(w io.Writer, ds []model.Diagnostic) {
	for _, d := range ds {
		ignored := d.Severity == "warning"
		if ignored {
			fmt.Fprint(w, "Ignoring ")
		}
		fmt.Fprint(w, d.Code)
		if d.Source != "" {
			fmt.Fprint(w, "  ", display(d.Source))
		}
		if d.Field != "" {
			fmt.Fprintf(w, " [%s]", display(d.Field))
		}
		fmt.Fprintln(w, " ", d.Message)
		if d.Hint != "" && !ignored {
			fmt.Fprintln(w, "  "+d.Hint)
		}
		if len(d.Candidates) > 0 {
			fmt.Fprintln(w, "  ", display(strings.Join(d.Candidates, ", ")))
		}
	}
}

func (r inventory) emptyMessage() string {
	kind := "shared"
	if r.workspace {
		kind = "shared or private"
	}
	return fmt.Sprintf("No %s configurations found in %s.", kind, display(r.Root))
}

func (r inventory) print(out, stderr io.Writer) {
	if t := r.Tools; t != nil {
		fmt.Fprintln(out, display(r.Root), r.Platform)
		fmt.Fprintf(out, "Java on PATH %q  JAVA_HOME usable=%t\n", t.JavaOnPath, t.JavaHomeUsable)
		fmt.Fprintf(out, "Gradle project=%t  wrapper %q usable=%t  PATH %q\n", t.GradleProject, t.Gradle.Wrapper, t.Gradle.WrapperUsable, t.Gradle.Installed)
		fmt.Fprintf(out, "Maven wrapper %q usable=%t  PATH %q\n", t.Maven.Wrapper, t.Maven.WrapperUsable, t.Maven.Installed)
	}
	if len(r.Configurations) == 0 {
		fmt.Fprintln(out, r.emptyMessage()+"\n"+emptyHint)
	} else {
		table(out, r.Configurations)
		suffix := ""
		if r.workspace {
			suffix = " --workspace"
		}
		fmt.Fprintf(out, "\nTry runs show 0%s or runs run 0%s. Numbers may change. Use full IDs in scripts.\n", suffix, suffix)
		for _, s := range r.Configurations {
			if statusText(s) == "ignorable" {
				fmt.Fprintln(out, "Ignorable entries launch with --ignore-unsupported, without their unsupported settings.")
				break
			}
		}
	}
	for _, s := range r.Configurations {
		diagnostics(stderr, s.Diagnostics)
	}
	diagnostics(stderr, r.Diagnostics)
}
