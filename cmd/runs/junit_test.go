package main

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestJUnit(t *testing.T) {
	f := integration(t, "gradle-junit")
	t.Setenv("TEST_MODE", "parent")
	for _, tc := range []struct {
		name             string
		selected, second int
	}{{"Selected", 1, 0}, {"Checks", 1, 1}, {"Inherited", 0, 1}} {
		out, stderr := f.cli(t, 0, "run", tc.name, "--trust")
		if strings.Count(out, "selected ran") != tc.selected || strings.Count(out, "second ran") != tc.second || strings.Contains(out, "failure ran") {
			t.Fatalf("%s: %s %s", tc.name, out, stderr)
		}
	}
	if err := os.Mkdir(filepath.Join(f.root, ".idea"), 0755); err != nil {
		t.Fatal(err)
	}
	const workspace = `<project version="4">
      <component name="PropertiesComponent">private editor state</component>
      <component name="RunManager">
        <configuration name="Failure" type="JUnit" temporary="true">
          <module name="checks.test"/>
          <option name="MAIN_CLASS_NAME" value="example.Unrelated"/>
          <option name="TEST_OBJECT" value="method"/>
          <option name="METHOD_NAME" value="failure"/>
          <method v="2"/>
        </configuration>
      </component>
    </project>`
	f.write(t, ".idea/workspace.xml", workspace)
	f.write(t, "build.gradle", `plugins { id 'java' }
repositories { mavenCentral() }
dependencies {
    testImplementation 'org.junit.jupiter:junit-jupiter:5.11.4'
    testRuntimeOnly 'org.junit.platform:junit-platform-launcher:1.11.4'
}
tasks.named("testClasses") { doLast { throw new GradleException("Make was disabled") } }
`)
	f.cli(t, 3, "show", "Failure")
	out, stderr := f.cli(t, 1, "run", "Failure", "--workspace", "--trust")
	if !strings.Contains(out, "failure ran") || strings.Contains(out, "selected ran") || !strings.Contains(stderr, "intentional failure") {
		t.Fatal(out, stderr)
	}
	if data, err := os.ReadFile(filepath.Join(f.root, ".idea/workspace.xml")); err != nil || string(data) != workspace {
		t.Fatal("modified workspace", err)
	}
	f.write(t, ".idea/workspace.xml", strings.Replace(workspace, `value="failure"`, `value="missing"`, 1))
	out, stderr = f.cli(t, 2, "run", "Failure", "--workspace", "--trust")
	if !strings.Contains(stderr, "E_JUNIT_NO_MATCH") || strings.Contains(out, " ran") {
		t.Fatal(out, stderr)
	}
	f.write(t, "build.gradle", "plugins { id 'java' }\n")
	_, stderr = f.cli(t, 5, "run", "Failure", "--workspace", "--trust")
	if !strings.Contains(stderr, "E_JUNIT_RUNTIME") {
		t.Fatal(stderr)
	}
}
