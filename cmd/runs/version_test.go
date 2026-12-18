package main

import (
	"debug/buildinfo"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestVersion(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "runs.exe")
	if out, err := exec.Command("go", "build", "-o", binary, ".").CombinedOutput(); err != nil {
		t.Fatalf("build CLI: %v\n%s", err, out)
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	// Remote go install requires the module path to match the repository.
	if info.Main.Path != "github.com/aeisele/runs" {
		t.Fatalf("module path %q", info.Main.Path)
	}
	if info.Main.Version == "" {
		t.Fatal("no version in the build info")
	}
	want := "runs " + info.Main.Version + "\n"
	out, err := exec.Command(binary, "--version").Output()
	if err != nil || string(out) != want {
		t.Fatalf("got %q, %v, want %q", out, err, want)
	}
	out, err = exec.Command(binary, "--version", "--json").Output()
	var report struct {
		SchemaVersion int    `json:"schemaVersion"`
		Text          string `json:"text"`
	}
	if err != nil || json.Unmarshal(out, &report) != nil || report.SchemaVersion != 1 || report.Text != want {
		t.Fatalf("got %s, %v", out, err)
	}
}
