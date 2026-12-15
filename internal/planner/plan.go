// Package planner describes the unresolved launch and its static blockers.
package planner

import (
	"context"
	"os"
	"path/filepath"
	"slices"

	"runs/internal/command"
	"runs/internal/model"
)

type Overrides struct {
	Module, JavaHome string
	Extra            []string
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
	Status             string             `json:"status"`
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
		RequiresTrust: true, Steps: []Step{}, Diagnostics: slices.Clone(spec.Diagnostics),
		Root: spec.ProjectRoot, ProjectPath: overrides.Module}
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
	p.Steps = []Step{
		{Kind: "resolve_gradle_project", Gradle: path, ProjectPath: p.ProjectPath},
		{Kind: runtimeStep},
		{Kind: "launch_jvm", Classpath: "deferred", Application: p.App},
	}
	return p
}
