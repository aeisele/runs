// Package planner describes the unresolved launch and its static blockers.
package planner

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"runs/internal/command"
	"runs/internal/model"
)

type Overrides struct {
	Module, JavaHome  string
	Extra             []string
	Debug             *Debug
	IgnoreUnsupported bool
}

type Debug struct {
	Address string `json:"address"`
	Suspend bool   `json:"suspend"`
}

func NewDebug(port int, noSuspend bool) *Debug {
	if port == 0 {
		port = 5005
	}
	return &Debug{Address: fmt.Sprintf("127.0.0.1:%d", port), Suspend: !noSuspend}
}

func (d Debug) option() string {
	suspend := "y"
	if !d.Suspend {
		suspend = "n"
	}
	return "-agentlib:jdwp=transport=dt_socket,server=y,suspend=" + suspend + ",address=" + d.Address
}

type Step struct {
	Kind        string      `json:"kind"`
	Gradle      string      `json:"gradle,omitempty"`
	ProjectPath string      `json:"projectPath,omitempty"`
	Classpath   string      `json:"classpath,omitempty"`
	Invocation  *Invocation `json:"invocation,omitempty"`
	*model.Application
}

type Invocation struct {
	Executable string            `json:"executable"`
	Args       model.Arguments   `json:"args"`
	WorkingDir string            `json:"workingDir"`
	Env        model.Environment `json:"env"`
	InheritEnv bool              `json:"inheritEnv"`
}

type Plan struct {
	SchemaVersion      int                `json:"schemaVersion"`
	ConfigurationID    string             `json:"configurationId"`
	ConfigurationIndex int                `json:"configurationIndex"`
	Source             string             `json:"source"`
	Workspace          string             `json:"workspace,omitempty"`
	Debug              *Debug             `json:"debug,omitempty"`
	JUnit              *model.JUnit       `json:"junit,omitempty"`
	Status             string             `json:"status"`
	IgnoreUnsupported  bool               `json:"ignoreUnsupported,omitempty"`
	RequiresTrust      bool               `json:"requiresTrust"`
	Blocked            bool               `json:"blocked"`
	Steps              []Step             `json:"steps"`
	Diagnostics        []model.Diagnostic `json:"diagnostics"`

	ExitCode    int                `json:"-"`
	Root        string             `json:"projectRoot"`
	Gradle      string             `json:"-"`
	ProjectPath string             `json:"-"`
	Java        string             `json:"-"`
	App         *model.Application `json:"-"`
	Invocation  *Invocation        `json:"-"`
	Wrapper     bool               `json:"-"`
}

func New(spec model.RunSpec, tools Tools, overrides Overrides) Plan {
	p := Plan{SchemaVersion: 1, ConfigurationID: spec.ID, ConfigurationIndex: spec.Index, Status: spec.Status,
		Source: spec.Source, Workspace: spec.Workspace, Debug: overrides.Debug, JUnit: spec.JUnit,
		RequiresTrust: true, Steps: []Step{}, Diagnostics: slices.Clone(spec.Diagnostics),
		Root: spec.ProjectRoot, ProjectPath: overrides.Module, IgnoreUnsupported: overrides.IgnoreUnsupported}
	// Drop settings the adapter marked as ignorable. The plan keeps them
	// as warnings so callers can report exactly what is not applied.
	if p.Status == model.Unsupported && p.IgnoreUnsupported && model.Ignorable(p.Diagnostics) {
		p.Status = model.Deferred
		if spec.Build != nil {
			p.Status = model.Supported
		}
		for i := range p.Diagnostics {
			p.Diagnostics[i].Severity = "warning"
		}
	}
	if p.Status != model.Deferred && p.Status != model.Supported {
		p.Blocked = true
		p.ExitCode = 4
		return p
	}
	fail := func(code int, d model.Diagnostic) {
		p.Blocked = true
		if p.ExitCode == 0 {
			p.ExitCode = code
		}
		p.Status = model.Invalid
		d.Source = spec.Source
		p.Diagnostics = append(p.Diagnostics, d)
	}
	if b := spec.Build; b != nil {
		if p.Debug != nil {
			fail(4, model.Error("E_UNSUPPORTED_DEBUG", "Build invocations do not identify a target JVM.", "Select an Application, Spring Boot or JUnit configuration."))
			return p
		}
		if overrides.Extra != nil || overrides.Module != "" || overrides.JavaHome != "" {
			fail(2, model.Error("E_USAGE", "Build configurations do not accept --module, --java-home or trailing arguments.", "Set the tasks, goals and options in the shared configuration."))
			return p
		}
		if st, err := os.Stat(b.WorkingDir); err != nil || !st.IsDir() || !filepath.IsAbs(b.WorkingDir) {
			fail(4, model.Error("E_WORKING_DIRECTORY", "Build working directory unavailable.", "Correct the configured Gradle project path or Maven working directory."))
		}
		t := tools.forBuild(p.Root, b.WorkingDir, b.Tool)
		path, problem := t.selectTool(b.Tool)
		if problem != nil {
			fail(5, *problem)
		}
		p.Wrapper = t.Wrapper != ""
		p.Invocation = &Invocation{Executable: path, Args: b.Args(), WorkingDir: b.WorkingDir, Env: b.Env, InheritEnv: b.InheritEnv}
		if !p.Blocked {
			if _, d := command.New(context.Background(), path, p.Invocation.Args, b.WorkingDir); d != nil {
				fail(4, *d)
			}
		}
		p.Steps = []Step{{Kind: "invoke_" + b.Tool, Invocation: p.Invocation}}
		return p
	}
	app := *spec.Application
	if p.JUnit != nil && overrides.Extra != nil {
		fail(2, model.Error("E_USAGE", "JUnit does not accept trailing program arguments.", "Use the class or method selector in the configuration."))
		return p
	}
	if p.Debug != nil {
		for _, arg := range app.VMArgs {
			if strings.HasPrefix(arg, "-agentlib:jdwp") || strings.HasPrefix(arg, "-Xrunjdwp") || strings.HasPrefix(arg, "-agentpath:") && strings.Contains(strings.ToLower(arg), "jdwp") {
				fail(4, model.Error("E_DEBUG_CONFLICT", "VM_PARAMETERS already sets a debug agent.", "Remove that agent before using debug."))
				return p
			}
		}
		app.VMArgs = append(slices.Clone(app.VMArgs), p.Debug.option())
	}
	if p.JUnit != nil {
		app.ProgramArgs = model.Arguments{}
	}
	if len(overrides.Extra) > 0 {
		app.ProgramArgs = append(slices.Clone(app.ProgramArgs), overrides.Extra...)
	}
	if overrides.JavaHome != "" {
		app.JDK = model.JDK{Source: "override", Home: overrides.JavaHome}
	}
	if app.JDK.Home != "" {
		p.Java = javaBin(app.JDK.Home)
		if !Executable(p.Java) {
			fail(5, model.Error("E_JDK_UNRESOLVED", "The requested application JDK cannot be used.", "Specify --java-home pointing to a JDK containing an executable bin/java."))
		}
	}
	if st, err := os.Stat(app.WorkingDir); err != nil || !st.IsDir() || !filepath.IsAbs(app.WorkingDir) {
		fail(4, model.Error("E_WORKING_DIRECTORY", "Working directory unavailable.", "Create the configured working directory or correct WORKING_DIRECTORY."))
	}
	path, problem := tools.Gradle.selectTool("Gradle")
	p.Wrapper = tools.Gradle.Wrapper != ""
	if problem != nil {
		fail(5, *problem)
	}
	if !tools.GradleProject {
		fail(5, model.Error("E_GRADLE_PROJECT", "No Gradle build or settings file at the project root.", "Set --root to a Gradle build containing the shared configurations."))
	}
	p.Gradle = path
	if !p.Blocked {
		if _, d := command.New(context.Background(), path, nil, p.Root); d != nil {
			fail(4, *d)
		}
	}
	p.App = &app
	runtimeStep := "resolve_runtime"
	if app.Build {
		runtimeStep = "build_and_resolve_runtime"
	}
	launch := "launch_jvm"
	if p.JUnit != nil {
		runtimeStep += "_test"
		launch = "launch_junit"
	}
	p.Steps = []Step{
		{Kind: "resolve_gradle_project", Gradle: path, ProjectPath: p.ProjectPath},
		{Kind: runtimeStep},
		{Kind: launch, Classpath: "deferred", Application: p.App},
	}
	return p
}
