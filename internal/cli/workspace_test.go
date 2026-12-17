package cli

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestWorkspacePrivacyAndIdentity(t *testing.T) {
	root := t.TempDir()
	write := func(path, data string) {
		t.Helper()
		path = filepath.Join(root, path)
		if err := os.MkdirAll(filepath.Dir(path), 0755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(data), 0755); err != nil {
			t.Fatal(err)
		}
	}
	const file = ".idea/workspace.xml"
	const xml = `<project version="4">
      <component name="PropertiesComponent"><configuration name="private-value"/></component>
      <component name="RunManager" selected="Application.Private">
        <configuration default="true" type="Application"><method v="2"/></configuration>
        <configuration name="Duplicate" type="Application">
            <option name="MAIN_CLASS_NAME" value="demo.Private"/>
            <envs><env name="API_KEY" value="private-value"/></envs>
            <method v="2"><option name="Make" enabled="true"/></method>
        </configuration>
        <configuration name="Private" type="Application" temporary="true" nameIsGenerated="true">
            <option name="MAIN_CLASS_NAME" value="demo.Temporary"/>
            <option name="VM_PARAMETERS" value="-Dtoken=private-value"/>
            <method v="2"/>
        </configuration>
        <configuration name="Inherit" type="Application">
            <option name="MAIN_CLASS_NAME" value="demo.Inherit"/>
        </configuration>
        <recent_temporary><list><item itemvalue="private-value"/></list></recent_temporary>
      </component>
    </project>`
	write(file, xml)
	write(".run/demo.run.xml", `<configuration name="Duplicate" type="Application"><option name="MAIN_CLASS_NAME" value="demo.Shared"/></configuration>`)
	write("settings.gradle", "")
	if runtime.GOOS == "windows" {
		write("gradlew.bat", "@echo invoked>marker\r\n")
	} else {
		write("gradlew", "#!/bin/sh\ntouch marker\n")
	}
	t.Chdir(root)
	const id = "intellij:.idea/workspace.xml#1"
	for _, command := range []string{"list", "doctor"} {
		if doc := jsonCommand(t, 0, command); strings.Contains(doc, "workspace") || strings.Contains(doc, "Private") {
			t.Fatal(doc)
		}
		doc := jsonCommand(t, 0, command, "--workspace")
		for _, want := range []string{id, `"workspace":"saved"`, `"workspace":"temporary"`, `"index":3`, "E_UNSUPPORTED_TEMPLATE"} {
			if !strings.Contains(doc, want) || strings.Contains(doc, "private-value") || strings.Contains(doc, "workspace.xml#0") {
				t.Fatal(doc)
			}
		}
	}
	jsonCommand(t, 3, "show", id)
	jsonCommand(t, 3, "show", "Private")
	jsonCommand(t, 3, "show", "Duplicate", "--workspace")
	if doc := jsonCommand(t, 0, "show", "Inherit", "--workspace"); !strings.Contains(doc, `"blocked":true`) {
		t.Fatal(doc)
	}
	for _, args := range [][]string{{"show", id}, {"show", "0"}, {"show", "1"}, {"show", "Private"}} {
		doc := jsonCommand(t, 0, append(args, "--workspace", "--batch")...)
		if strings.Contains(doc, "private-value") || !strings.Contains(doc, "workspace.xml") || !strings.Contains(doc, "<redacted>") && !strings.Contains(doc, "redacted") {
			t.Fatal(doc)
		}
	}
	asked := answer(t, false)
	for _, command := range []string{"run", "debug"} {
		_, stderr := invoke(t, 1, command, "1", "--workspace")
		if strings.Contains(stderr, "private-value") || !strings.Contains(stderr, "[1] Private") || !strings.Contains(stderr, "private, temporary") || !strings.Contains(stderr, "-Dtoken=<redacted>") {
			t.Fatal(stderr)
		}
	}
	if len(*asked) != 2 {
		t.Fatal(*asked)
	}
	invoke(t, 4, "run", "Inherit", "--workspace", "--batch")
	if _, err := os.Stat("marker"); !os.IsNotExist(err) {
		t.Fatal("executed wrapper while inspecting or blocked")
	}
	if out, _ := invoke(t, 0, "__complete", "run", "Priv"); out != "" {
		t.Fatal(out)
	}
	if out, _ := invoke(t, 0, "__complete", "run", "--workspace", "Priv"); out != "Private\n" {
		t.Fatal(out)
	}
	if data, err := os.ReadFile(file); err != nil || string(data) != xml {
		t.Fatal("changed private file", err)
	}
	write(file, "<bad>")
	if doc := jsonCommand(t, 0, "list"); strings.Contains(doc, "E_INVALID_XML") {
		t.Fatal(doc)
	}
	if doc := jsonCommand(t, 0, "list", "--workspace"); !strings.Contains(doc, "E_INVALID_XML") || !strings.Contains(doc, "demo.run.xml") {
		t.Fatal(doc)
	}
}

func TestDebugOptions(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "gradle-java")
	for _, bad := range []string{"0", "-1", "65536", "1.5", "*:5005", "999999999999999999999"} {
		invoke(t, 2, "debug", "0", "--port", bad)
	}
	for _, args := range [][]string{{"show", "0", "--no-suspend"}, {"run", "0", "--port", "5555"}, {"debug", "--json", "0"}, {"run", "--debug", "0"}, {"debug", "0", "--port", "10", "--port", "11"}} {
		invoke(t, 2, args...)
	}
	// A fake wrapper is sufficient for a declined JVM launch even without Gradle.
	dir := t.TempDir()
	xml, err := os.ReadFile(filepath.Join(root, ".run", "Exit42.run.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(dir, ".run"), 0755); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	wrapper := "gradlew"
	if runtime.GOOS == "windows" {
		wrapper += ".bat"
	}
	for path, content := range map[string]string{"settings.gradle": "", ".run/Exit.run.xml": string(xml), wrapper: ""} {
		if err := os.WriteFile(path, []byte(content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	invoke(t, 2, "debug", "0")
	answer(t, false)
	_, stderr := invoke(t, 1, "debug", "0")
	if !strings.Contains(stderr, "suspend=y,address=127.0.0.1:5005") || !strings.Contains(stderr, "waits for a debugger") || !strings.Contains(stderr, "SocketAttach:hostname=127.0.0.1,port=5005") {
		t.Fatal(stderr)
	}
	_, stderr = invoke(t, 1, "debug", "0", "--port", "5123", "--no-suspend")
	if !strings.Contains(stderr, "suspend=n,address=127.0.0.1:5123") {
		t.Fatal(stderr)
	}
	if _, stderr := invoke(t, 1, "run", "0"); strings.Contains(stderr, "jdwp") {
		t.Fatal(stderr)
	}
	if doc := jsonCommand(t, 0, "show", "0"); strings.Contains(doc, "jdwp") {
		t.Fatal(doc)
	}
	conflict := strings.Replace(string(xml), "</configuration>", `<option name="VM_PARAMETERS" value="-agentlib:jdwp=transport=dt_socket"/></configuration>`, 1)
	if err := os.WriteFile(".run/Exit.run.xml", []byte(conflict), 0644); err != nil {
		t.Fatal(err)
	}
	if _, stderr := invoke(t, 4, "debug", "0"); !strings.Contains(stderr, "E_DEBUG_CONFLICT") {
		t.Fatal(stderr)
	}
	invoke(t, 4, "debug", "0", "--batch")
}

func TestJUnitAndBuildDebug(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "gradle-junit")
	doc := jsonCommand(t, 0, "list", "--root", root)
	for _, part := range []string{`"kind":"junit"`, `"selector":"method"`, `"class":"example.Checks"`, `"method":"selected"`, `"module":"checks.test"`} {
		if !strings.Contains(doc, part) {
			t.Fatal(doc)
		}
	}
	invoke(t, 2, "run", "Selected", "--root", root, "--batch", "--", "more")
	for _, name := range []string{"gradle-tasks", "maven"} {
		root := filepath.Join("..", "..", "testdata", name)
		if _, stderr := invoke(t, 4, "debug", "0", "--root", root, "--batch"); !strings.Contains(stderr, "E_UNSUPPORTED_DEBUG") {
			t.Fatal(stderr)
		}
	}
}
