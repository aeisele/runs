// Package cli owns the invocation-scoped trust boundary and public output.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	"runs/internal/discovery"
	"runs/internal/gradle"
	"runs/internal/intellij"
	"runs/internal/model"
	"runs/internal/planner"
	"runs/internal/process"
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
			text = "runs 0.1.0-dev\n"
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
	interactive := !o.json && terminal(stdin) && terminal(out) && terminal(stderr) && os.Getenv("TERM") != "dumb"
	if (o.command == "plan" && o.target == "") || (pick && !interactive) {
		return needSelector()
	}

	root, err := discovery.Root(".", o.root, o.workspace)
	if err != nil {
		return fail(1, model.Error("E_ROOT_NOT_FOUND", "No accessible project root.", "Specify --root with a project directory."))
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
		diagnostics(stderr, report.Diagnostics)
		if len(specs) == 0 {
			return fail(3, model.Error("E_CONFIG_NOT_FOUND", report.emptyMessage(), emptyHint))
		}
		term := openScreen(stdin.(*os.File), stderr.(*os.File))
		if term == nil {
			return needSelector()
		}
		command, selector, ok := pickConfiguration(ctx, term, stderr, report, specs, o)
		if !ok {
			return 0
		}
		o.command, o.target = command, selector
		if command == "debug" && o.overrides.Debug == nil {
			o.overrides.Debug = planner.NewDebug(0, false)
		}
	}
	spec, d := discovery.Lookup(specs, o.target)
	if d != nil {
		return fail(3, append([]model.Diagnostic{*d}, report.Diagnostics...)...)
	}
	if o.command == "show" {
		if o.json {
			return emit(struct {
				SchemaVersion int `json:"schemaVersion"`
				model.RunSpec
			}{1, spec}, 0)
		}
		heading(out, spec.Summary, statusText(spec.Summary))
		application(out, spec.Application)
		if b := spec.Build; b != nil {
			detail(out, "Arguments", fmt.Sprintf("%q", b.Args().Redacted()))
			detail(out, "Directory", b.WorkingDir)
			environment(out, b.Env, b.InheritEnv)
		}
		diagnostics(stderr, spec.Diagnostics)
		return 0
	}

	tools := planner.Inspect(root)
	plan := planner.New(spec, tools, o.overrides)
	if o.command == "plan" {
		if o.json {
			return emit(plan, plan.ExitCode)
		}
		heading(out, spec.Summary, plan.Status)
		if plan.Blocked {
			detail(out, "Launch", "Blocked. See diagnostics.")
		} else {
			detail(out, "Launch", "Requires --trust")
		}
		for i, step := range plan.Steps {
			fmt.Fprintf(out, "\n%d. %s\n", i+1, strings.ReplaceAll(step.Kind, "_", " "))
			if step.Gradle != "" {
				detail(out, "Gradle", step.Gradle)
				if step.ProjectPath != "" {
					detail(out, "Project", step.ProjectPath)
				}
			}
			application(out, step.Application)
			if b := step.Invocation; b != nil {
				detail(out, "Executable", b.Executable)
				detail(out, "Arguments", fmt.Sprintf("%q", b.Args.Redacted()))
				detail(out, "Directory", b.WorkingDir)
				environment(out, b.Env, b.InheritEnv)
			}
		}
		diagnostics(stderr, plan.Diagnostics)
		return plan.ExitCode
	}
	// All process creation, including the project graph query, is below this gate.
	if plan.ExitCode == 2 {
		return fail(2, plan.Diagnostics...)
	}
	if !o.trust {
		message := fmt.Sprintf("Selected [%d] %q. Running it can execute arbitrary repository code.", spec.Index, spec.Name)
		d := model.Error("E_TRUST_REQUIRED", message, retryHint(o, os.Args[0]))
		return fail(6, append([]model.Diagnostic{d}, plan.Diagnostics...)...)
	}
	if plan.Blocked {
		return fail(plan.ExitCode, plan.Diagnostics...)
	}
	for _, d := range plan.Diagnostics {
		if d.Severity == "warning" {
			diagnostics(stderr, []model.Diagnostic{d})
		}
	}
	if plan.Wrapper {
		fmt.Fprintln(stderr, "Using the repository wrapper. It may download its declared build tool distribution.")
	}
	if plan.Invocation != nil {
		code, d := process.Run(ctx, *plan.Invocation, stdin, out, stderr)
		if d != nil {
			return fail(code, *d)
		}
		return code
	}
	if slices.Contains(plan.App.Defaulted, "buildBeforeLaunch") {
		fmt.Fprintln(stderr, "No before-launch list specified. Using the standard Make default.")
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
	if debug := plan.Debug; debug != nil {
		// jdb -attach means shared memory on Windows. Name the socket connector.
		host, port, _ := strings.Cut(debug.Address, ":")
		fmt.Fprintf(stderr, "Starting JVM with JDWP on %s (suspend=%t). Attach a debugger, for example\n  jdb -connect com.sun.jdi.SocketAttach:hostname=%s,port=%s\n", debug.Address, debug.Suspend, host, port)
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
		fmt.Fprintf(out, "\nTry runs show 0%s or runs plan 0%s. Numbers may change. Use full IDs in scripts.\n", suffix, suffix)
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
