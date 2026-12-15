package discovery

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestRoot(t *testing.T) {
	for _, name := range []string{".run", ".idea/runConfigurations", ".git", "settings.gradle", "settings.gradle.kts", "build.gradle", "build.gradle.kts", "pom.xml"} {
		parent := t.TempDir()
		inner := filepath.Join(parent, "nested")
		start := filepath.Join(inner, "subdir")
		if err := os.MkdirAll(start, 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(filepath.Join(parent, ".git"), 0755); err != nil {
			t.Fatal(err)
		}
		path := filepath.Join(inner, name)
		if name == ".run" || name == ".idea/runConfigurations" {
			if err := os.MkdirAll(path, 0755); err != nil {
				t.Fatal(err)
			}
		} else if err := os.WriteFile(path, nil, 0644); err != nil {
			t.Fatal(err)
		}
		if got, err := Root(start, "", false); err != nil || got != inner {
			t.Errorf("%s: %q, %v", name, got, err)
		}
		if got, err := Root(start, parent, false); err != nil || got != parent {
			t.Errorf("override: %q, %v", got, err)
		}
		if _, err := Root(start, filepath.Join(parent, "missing"), false); err == nil {
			t.Error("accepted missing root")
		}
	}
}

func TestBoundedSharedFiles(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation may be unavailable")
	}
	root := t.TempDir()
	outside := t.TempDir()
	for _, dir := range []string{".run/nested", ".idea"} {
		if err := os.MkdirAll(filepath.Join(root, dir), 0755); err != nil {
			t.Fatal(err)
		}
	}
	for _, path := range []string{".idea/workspace.xml", ".run/private.xml", ".run/nested/app.run.xml", ".run/app.run.xml"} {
		if err := os.WriteFile(filepath.Join(root, path), nil, 0644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(root, ".run/huge.run.xml"), make([]byte, maxFile+1), 0644); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(outside, "external.xml")
	if err := os.WriteFile(secret, nil, 0644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(secret, filepath.Join(root, ".run/bad.run.xml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("../.idea/workspace.xml", filepath.Join(root, ".run/private.run.xml")); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(root, ".idea/runConfigurations")); err != nil {
		t.Fatal(err)
	}
	var visited []string
	ds := Scan(root, false, func(path string, data []byte) { visited = append(visited, path) })
	if len(visited) != 1 || visited[0] != ".run/app.run.xml" || len(ds) != 4 {
		t.Fatalf("%v, %+v", visited, ds)
	}
}

func TestWorkspaceOnlyMarkerAndSymlinks(t *testing.T) {
	parent := t.TempDir()
	inner := filepath.Join(parent, "nested")
	for _, dir := range []string{filepath.Join(parent, ".git"), filepath.Join(inner, ".idea")} {
		if err := os.MkdirAll(dir, 0755); err != nil {
			t.Fatal(err)
		}
	}
	file := filepath.Join(inner, Workspace)
	if err := os.WriteFile(file, []byte("<project/>"), 0644); err != nil {
		t.Fatal(err)
	}
	for _, include := range []bool{false, true} {
		root, err := Root(inner, "", include)
		if err != nil || include && root != inner || !include && root != parent {
			t.Fatal(root, err)
		}
	}
	if runtime.GOOS == "windows" {
		return
	}
	if err := os.Rename(file, file+".real"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(file+".real", file); err != nil {
		t.Fatal(err)
	}
	visit := func(path string, data []byte) { t.Fatal("read symlinked workspace", path) }
	if ds := Scan(inner, false, visit); len(ds) != 0 {
		t.Fatal(ds)
	}
	if ds := Scan(inner, true, visit); len(ds) != 1 || ds[0].Source != Workspace {
		t.Fatal(ds)
	}
}
