// Package gradle performs the trusted part of Application resolution.
package gradle

import (
	"context"
	_ "embed"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/aeisele/runs/internal/command"
	"github.com/aeisele/runs/internal/model"
	"github.com/aeisele/runs/internal/planner"
)

//go:embed probe.gradle
var script []byte

type request struct {
	SourceSet       string `json:"sourceSet"`
	TestClass       string `json:"testClass,omitempty"`
	Root            string `json:"root"`
	Task            string `json:"task"`
	Path            string `json:"path"`
	Build           bool   `json:"build"`
	Launcher        bool   `json:"launcher"`
	IncludeProvided bool   `json:"includeProvided"`
	Ignore          bool   `json:"ignoreUnsupported"`
}

type response struct {
	Projects  []project `json:"projects"`
	Error     string    `json:"error"`
	Classpath []string  `json:"classpath"`
	Java      string    `json:"java"`
	Ignored   []string  `json:"ignored"`
}

type Runtime struct {
	Java      string
	Classpath string
	// Ignored lists settings dropped during resolution by --ignore-unsupported.
	Ignored []string
}

func probeFailure() *model.Diagnostic {
	d := model.Error("E_GRADLE_PROBE_FAILED", "Gradle did not return a valid result.", "Check the build, Gradle version and locally installed Java toolchains.")
	return &d
}

func Resolve(ctx context.Context, p planner.Plan, log io.Writer) (Runtime, *model.Diagnostic) {
	dir, err := os.MkdirTemp("", "runs")
	if err != nil {
		return Runtime{}, probeFailure()
	}
	defer os.RemoveAll(dir)
	dir, err = filepath.Abs(dir)
	if err != nil {
		return Runtime{}, probeFailure()
	}
	init := filepath.Join(dir, "probe.gradle")
	if err := os.WriteFile(init, script, 0600); err != nil {
		return Runtime{}, probeFailure()
	}
	req := request{Root: p.Root, Task: filepath.Base(dir), Build: p.App.Build, Launcher: p.Java == ""}
	req.SourceSet = "main"
	if p.JUnit != nil {
		req.SourceSet = "test"
		req.TestClass = p.JUnit.Class
	}
	req.IncludeProvided = p.App.SpringBoot != nil && p.App.SpringBoot.IncludeProvided
	req.Ignore = p.IgnoreUnsupported

	probe := func() (response, *model.Diagnostic) {
		input := filepath.Join(dir, "request.json")
		data, err := json.Marshal(req)
		if err != nil || os.WriteFile(input, data, 0600) != nil {
			return response{}, probeFailure()
		}
		cmd, diagnostic := command.New(ctx, p.Gradle, []string{
			"--quiet", "--console=plain", "--no-configuration-cache", "--no-configure-on-demand",
			"-Dorg.gradle.java.installations.auto-download=false", "--init-script", init,
			"-PrunsProbeRequest=" + input, ":" + req.Task}, p.Root)
		if diagnostic != nil {
			return response{}, diagnostic
		}
		cmd.Stdout = log
		cmd.Stderr = log
		if err := cmd.Run(); err != nil {
			return response{}, probeFailure()
		}
		output := filepath.Join(dir, "response.json")
		result, err := readResponse(output)
		if err != nil || os.Remove(output) != nil {
			return response{}, probeFailure()
		}
		switch result.Error {
		case "":
			return result, nil
		case "build":
			d := model.Error("E_UNSUPPORTED_BUILD", "Composite builds or a different Gradle root are unsupported.", "Select a standalone Gradle root with --root.")
			return response{}, &d
		case "jpms":
			d := model.Error("E_UNSUPPORTED_MODULE_PATH", "JPMS launches are unsupported.", "Select a non-modular JVM source set.")
			return response{}, &d
		case "testClass":
			d := model.Error("E_JUNIT_NO_MATCH", "The selected JUnit class was not found in the Gradle test outputs.", "Check MAIN_CLASS_NAME and the test module, or enable Make to compile tests.")
			return response{}, &d
		case "provided":
			d := model.Error("E_UNSUPPORTED_PROVIDED_SCOPE", "Spring Boot requests compile-only dependencies beyond the verified runtime classpath.", "Disable INCLUDE_PROVIDED_SCOPE, or pass --ignore-unsupported to launch on the runtime classpath alone.")
			d.Field = "INCLUDE_PROVIDED_SCOPE"
			return response{}, &d
		case "warProvided":
			d := model.Error("E_UNSUPPORTED_PROVIDED_SCOPE", "Gradle WAR provided dependencies cannot be mapped reliably to the IntelliJ runtime classpath.", "Use a conventional JVM main source set without providedCompile or providedRuntime dependencies, or launch in IntelliJ.")
			d.Field = "INCLUDE_PROVIDED_SCOPE"
			return response{}, &d
		default:
			return response{}, probeFailure()
		}
	}
	graph, problem := probe()
	if problem != nil {
		return Runtime{}, problem
	}
	req.Path, problem = selectProject(graph.Projects, p.App.Module, p.ProjectPath, req.SourceSet)
	if problem != nil {
		return Runtime{}, problem
	}
	result, problem := probe()
	if problem != nil {
		return Runtime{}, problem
	}
	if p.Java != "" {
		result.Java = p.Java
	}
	return validate(result)
}

func readResponse(path string) (response, error) {
	var r response
	f, err := os.Open(path)
	if err != nil {
		return r, err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, 16<<20+1))
	if err != nil || len(data) > 16<<20 {
		return r, io.ErrUnexpectedEOF
	}
	err = json.Unmarshal(data, &r)
	return r, err
}

func validate(r response) (Runtime, *model.Diagnostic) {
	if !planner.Executable(r.Java) {
		d := model.Error("E_JDK_UNRESOLVED", "No usable Java launcher was resolved.", "Install the required toolchain or supply --java-home.")
		return Runtime{}, &d
	}
	valid := len(r.Classpath) > 0
	for _, path := range r.Classpath {
		// Nonexistent resource directories can be valid Gradle entries.
		if !filepath.IsAbs(path) || strings.ContainsAny(path, string(filepath.ListSeparator)+"\x00") || filepath.Base(path) == "*" {
			valid = false
		}
	}
	if !valid {
		d := model.Error("E_CLASSPATH_UNRESOLVED", "Empty or unrepresentable Gradle runtime classpath.", "Use absolute entries without the platform classpath separator or wildcards.")
		return Runtime{}, &d
	}
	return Runtime{Java: r.Java, Classpath: strings.Join(r.Classpath, string(filepath.ListSeparator)), Ignored: r.Ignored}, nil
}
