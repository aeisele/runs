// Package planner describes the unresolved launch and its static blockers.
package planner

import (
	"os"
	"path/filepath"
	"slices"

	"runs/internal/model"
)

type Overrides struct {
	Module, JavaHome string
	Extra            []string
}

type Step struct {
	Kind        string `json:"kind"`
	Gradle      string `json:"gradle,omitempty"`
	ProjectPath string `json:"projectPath,omitempty"`
	Classpath   string `json:"classpath,omitempty"`
	*model.Application
}

type Plan struct {
	SchemaVersion   int                `json:"schemaVersion"`
	ConfigurationID string             `json:"configurationId"`
	Status          string             `json:"status"`
	RequiresTrust   bool               `json:"requiresTrust"`
	Blocked         bool               `json:"blocked"`
	Steps           []Step             `json:"steps"`
	Diagnostics     []model.Diagnostic `json:"diagnostics"`

	ExitCode    int                `json:"-"`
	Root        string             `json:"projectRoot"`
	Gradle      string             `json:"-"`
	ProjectPath string             `json:"-"`
	Java        string             `json:"-"`
	App         *model.Application `json:"-"`
}

func New(spec model.RunSpec, tools Tools, overrides Overrides) Plan {
	p := Plan{SchemaVersion: 1, ConfigurationID: spec.ID, Status: spec.Status,
		RequiresTrust: true, Steps: []Step{}, Diagnostics: slices.Clone(spec.Diagnostics),
		Root: spec.ProjectRoot, ProjectPath: overrides.Module}
	if p.Status != model.Deferred {
		p.Blocked = true
		p.ExitCode = 4
		return p
	}
	app := *spec.Application
	if len(overrides.Extra) > 0 {
		app.ProgramArgs = append(slices.Clone(app.ProgramArgs), overrides.Extra...)
	}
	if overrides.JavaHome != "" {
		app.JDK = model.JDK{Source: "override", Home: overrides.JavaHome}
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
	if app.JDK.Home != "" {
		p.Java = javaBin(app.JDK.Home)
		if !Executable(p.Java) {
			fail(5, model.Error("E_JDK_UNRESOLVED", "The requested application JDK cannot be used.", "Specify --java-home pointing to a JDK containing an executable bin/java."))
		}
	}
	if st, err := os.Stat(app.WorkingDir); err != nil || !st.IsDir() || !filepath.IsAbs(app.WorkingDir) {
		fail(4, model.Error("E_WORKING_DIRECTORY", "Working directory unavailable.", "Create the configured working directory or correct WORKING_DIRECTORY."))
	}
	path, problem := tools.Gradle.selectGradle()
	if problem != nil {
		fail(5, *problem)
	}
	if !tools.GradleProject {
		fail(5, model.Error("E_GRADLE_PROJECT", "No Gradle build or settings file at the project root.", "Set --root to a Gradle build containing the shared configurations."))
	}
	p.Gradle = path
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
