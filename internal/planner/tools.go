package planner

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"runs/internal/discovery"
	"runs/internal/model"
)

type Tool struct {
	Wrapper       string `json:"wrapper,omitempty"`
	WrapperUsable bool   `json:"wrapperUsable"`
	Installed     string `json:"installed,omitempty"`
}

type Tools struct {
	Gradle         Tool   `json:"gradle"`
	Maven          Tool   `json:"maven"`
	JavaOnPath     string `json:"javaOnPath,omitempty"`
	JavaHomeUsable bool   `json:"javaHomeUsable"`
	GradleProject  bool   `json:"gradleProject"`
}

func installed(name string) string {
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		return ""
	}
	return path
}

func locate(root, tool, wrapper string) Tool {
	t := Tool{Installed: installed(tool)}
	path := filepath.Join(root, wrapper)
	if _, err := os.Lstat(path); !os.IsNotExist(err) {
		t.Wrapper = path
		t.WrapperUsable = Executable(path)
	}
	return t
}

func Inspect(root string) Tools {
	g, m := "gradlew", "mvnw"
	if runtime.GOOS == "windows" {
		g += ".bat"
		m += ".cmd"
	}
	return Tools{
		Gradle: locate(root, "gradle", g), Maven: locate(root, "mvn", m),
		JavaOnPath: installed("java"), JavaHomeUsable: Executable(javaBin(os.Getenv("JAVA_HOME"))),
		GradleProject: discovery.HasGradle(root),
	}
}

func Executable(path string) bool {
	if !filepath.IsAbs(path) {
		return false
	}
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return false
	}
	_, err = exec.LookPath(path)
	return err == nil
}

func javaBin(home string) string {
	if !filepath.IsAbs(home) {
		return ""
	}
	name := "java"
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(home, "bin", name)
}

func (t Tool) selectTool(name string) (string, *model.Diagnostic) {
	path := t.Wrapper
	if path != "" && !t.WrapperUsable {
		d := model.Error("E_WRAPPER_UNUSABLE", "The repository "+name+" wrapper cannot be executed.", "Check the wrapper file and its execute permission. No fallback was selected.")
		return "", &d
	}
	if path == "" {
		path = t.Installed
	}
	if path == "" {
		d := model.Error("E_TOOL_NOT_FOUND", name+" is unavailable.", "Provide a repository wrapper or put the build tool on PATH.")
		return "", &d
	}
	if runtime.GOOS == "windows" && !strings.EqualFold(filepath.Ext(path), ".exe") {
		d := model.Error("E_WRAPPER_UNUSABLE", "Windows script launch is unsupported in this version.", "Use a native Gradle executable or a POSIX host.")
		return "", &d
	}
	return path, nil
}

// A build may target a nested project with its own wrapper. Stop at
// the selected root, including when a nearer wrapper is unusable.
func (tools Tools) forBuild(root, dir, tool string) Tool {
	t, wrapper := tools.Gradle, "gradlew"
	if tool == "maven" {
		t, wrapper = tools.Maven, "mvnw"
	}
	if runtime.GOOS == "windows" {
		if tool == "maven" {
			wrapper += ".cmd"
		} else {
			wrapper += ".bat"
		}
	}
	rel, err := filepath.Rel(root, dir)
	if err != nil || !filepath.IsLocal(rel) {
		return t
	}
	for rel != "." {
		path := filepath.Join(root, rel, wrapper)
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Wrapper = path
			t.WrapperUsable = Executable(path)
			break
		}
		rel = filepath.Dir(rel)
	}
	return t
}
