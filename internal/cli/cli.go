// Package cli owns the invocation-scoped trust boundary and public output.
package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"maps"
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
	SchemaVersion  int                `json:"schemaVersion"`
	Root           string             `json:"root"`
	Platform       string             `json:"platform,omitempty"`
	Tools          *planner.Tools     `json:"tools,omitempty"`
	Configurations []model.Summary    `json:"configurations"`
	Diagnostics    []model.Diagnostic `json:"diagnostics"`
}

func scan(root string) (inventory, []model.RunSpec) {
	report := inventory{SchemaVersion: 1, Root: root, Configurations: []model.Summary{}}
	home, _ := os.UserHomeDir()
	var specs []model.RunSpec
	var problems []model.Diagnostic
	report.Diagnostics = discovery.Scan(root, func(path string, data []byte) {
		items, d := intellij.Decode(root, home, path, data)
		if d != nil {
			problems = append(problems, *d)
			return
		}
		for _, s := range items {
			specs = append(specs, s)
			report.Configurations = append(report.Configurations, s.Summary)
		}
	})
	report.Diagnostics = append(report.Diagnostics, problems...)
	return report, specs
}

func Main(ctx context.Context, args []string, stdin io.Reader, out, stderr io.Writer) int {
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
		return fail(2, model.Error("E_USAGE", err.Error(), "See runs --help."))
	}
	if o.command == "--help" || o.command == "-h" || o.command == "--version" {
		text := help
		if o.command == "--version" {
			text = "runs 0.1.0-dev\n"
		}
		if o.json {
			return emit(map[string]any{"schemaVersion": 1, "text": text}, 0)
		}
		fmt.Fprint(out, text)
		return 0
	}

	root, err := discovery.Root(".", o.root)
	if err != nil {
		return fail(1, model.Error("E_ROOT_NOT_FOUND", "No accessible project root.", "Specify --root with a project directory."))
	}
	report, specs := scan(root)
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
		fmt.Fprintf(out, "%s  %s  %s  %s\n", spec.Name, spec.ID, spec.Type, spec.Status)
		application(out, spec.Application)
		if b := spec.Build; b != nil {
			fmt.Fprintf(out, "  %s %q\n  Directory %s\n  Environment names %q  inherit=%t\n", b.Tool, b.Args().Redacted(), b.WorkingDir, slices.Sorted(maps.Keys(b.Env)), b.InheritEnv)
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
		fmt.Fprintf(out, "%s  %s  requires --trust  blocked=%t\n", plan.ConfigurationID, plan.Status, plan.Blocked)
		for _, step := range plan.Steps {
			fmt.Fprintln(out, step.Kind, step.Gradle, step.ProjectPath)
			application(out, step.Application)
			if b := step.Invocation; b != nil {
				fmt.Fprintf(out, "  %q %q\n  Directory %s\n  Environment names %q  inherit=%t\n", b.Executable, b.Args.Redacted(), b.WorkingDir, slices.Sorted(maps.Keys(b.Env)), b.InheritEnv)
			}
		}
		diagnostics(stderr, plan.Diagnostics)
		return plan.ExitCode
	}
	// All process creation, including the project graph query, is below this gate.
	if plan.ExitCode == 2 {
		return fail(2, plan.Diagnostics...)
	}
	if o.command != "run" || !o.trust {
		return fail(6, model.Error("E_TRUST_REQUIRED", "Running a configuration can execute arbitrary repository code.", "Review the repository and pass --trust for this invocation."))
	}
	if plan.Blocked {
		return fail(plan.ExitCode, plan.Diagnostics...)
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
		fmt.Fprintln(stderr, "No before-launch list specified. Using the standard Application Make default. Private IDE templates are unavailable.")
	}
	if boot := plan.App.SpringBoot; boot != nil {
		if boot.Optimize {
			fmt.Fprintln(stderr, "Spring Boot launch optimization sets -noverify and -XX:TieredStopAtLevel=1.")
		}
		if boot.JMX {
			fmt.Fprintln(stderr, "Spring Boot enables the local JMX agent and exposes management endpoints to it.")
		}
	}
	rt, d := gradle.Resolve(ctx, plan, stderr)
	if d != nil {
		if strings.HasPrefix(d.Code, "E_UNSUPPORTED_") {
			return fail(4, *d)
		}
		return fail(5, *d)
	}
	code, d := process.Launch(ctx, rt, *plan.App, stdin, out, stderr)
	if d != nil {
		return fail(code, *d)
	}
	return code
}

func diagnostics(w io.Writer, ds []model.Diagnostic) {
	for _, d := range ds {
		fmt.Fprint(w, d.Code)
		if d.Source != "" {
			fmt.Fprint(w, "  ", d.Source)
		}
		if d.Field != "" {
			fmt.Fprintf(w, " [%s]", d.Field)
		}
		fmt.Fprintln(w, " ", d.Message, d.Hint)
		if len(d.Candidates) > 0 {
			fmt.Fprintln(w, "  ", strings.Join(d.Candidates, ", "))
		}
	}
}

func application(w io.Writer, app *model.Application) {
	if app == nil {
		return
	}
	fmt.Fprintf(w, "  Main %s  module %q  build=%t\n", app.MainClass, app.Module, app.Build)
	fmt.Fprintf(w, "  Java %s %s  classpath deferred\n", app.JDK.Source, app.JDK.Home)
	fmt.Fprintf(w, "  VM %q\n  Arguments %q\n  Directory %s\n", app.VMArgs.Redacted(), app.ProgramArgs.Redacted(), app.WorkingDir)
	fmt.Fprintf(w, "  Environment names %q  inherit=%t\n", slices.Sorted(maps.Keys(app.Env)), app.InheritEnv)
	fmt.Fprintf(w, "  Defaults %s\n", strings.Join(app.Defaulted, ", "))
	if boot := app.SpringBoot; boot != nil {
		fmt.Fprintf(w, "  Spring Boot  include provided=%t  JMX=%t  optimize=%t\n", boot.IncludeProvided, boot.JMX, boot.Optimize)
		for _, src := range boot.Generated {
			fmt.Fprintf(w, "    VM[%d] from %s\n", src.Index, src.Field)
		}
	}
}

func (r inventory) print(out, stderr io.Writer) {
	if t := r.Tools; t != nil {
		fmt.Fprintln(out, r.Root, r.Platform)
		fmt.Fprintf(out, "Java on PATH %q  JAVA_HOME usable=%t\n", t.JavaOnPath, t.JavaHomeUsable)
		fmt.Fprintf(out, "Gradle project=%t  wrapper %q usable=%t  PATH %q\n", t.GradleProject, t.Gradle.Wrapper, t.Gradle.WrapperUsable, t.Gradle.Installed)
		fmt.Fprintf(out, "Maven wrapper %q usable=%t  PATH %q\n", t.Maven.Wrapper, t.Maven.WrapperUsable, t.Maven.Installed)
	}
	for _, s := range r.Configurations {
		fmt.Fprintf(out, "%s\t%s\t%s\t%s\n", s.ID, s.Name, s.Kind, s.Status)
		diagnostics(stderr, s.Diagnostics)
	}
	diagnostics(stderr, r.Diagnostics)
}
