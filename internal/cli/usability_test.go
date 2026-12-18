package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"
)

func TestSelectorInventory(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "intellij")
	ids := []string{"intellij:.idea/runConfigurations/second.xml#0", "intellij:.run/duplicate.run.xml#0", "intellij:.run/duplicate.run.xml#1"}
	for _, command := range []string{"list", "doctor"} {
		doc := jsonCommand(t, 0, command, "--root", root)
		var result inventory
		if err := json.Unmarshal([]byte(doc), &result); err != nil || len(result.Configurations) != len(ids) || !strings.Contains(doc, `"index":0`) {
			t.Fatal(doc)
		}
		for i, s := range result.Configurations {
			if s.ID != ids[i] || s.Index != i {
				t.Fatal(s)
			}
			byID := jsonCommand(t, 0, "show", s.ID, "--root", root)
			byIndex := jsonCommand(t, 0, "show", strconv.Itoa(i), "--root", root)
			if byID != byIndex || !strings.Contains(byIndex, fmt.Sprintf(`"index":%d`, i)) {
				t.Fatal(byID, byIndex)
			}
		}
	}
	show := jsonCommand(t, 0, "show", "2", "--root", root)
	if !strings.Contains(show, `"index":2`) || !strings.Contains(show, ids[2]) || !strings.Contains(show, "JUnit") || !strings.Contains(show, `"blocked":true`) {
		t.Fatal(show)
	}
	for _, query := range []string{"3", strings.Repeat("9", 100)} {
		if doc := jsonCommand(t, 3, "show", query, "--root", root); !strings.Contains(doc, "E_INDEX_OUT_OF_RANGE") || !strings.Contains(doc, "0 through 2") {
			t.Fatal(doc)
		}
	}
	_, stderr := invoke(t, 4, "run", "2", "--batch", "--root", root)
	if !strings.Contains(stderr, "JUnit") {
		t.Fatal(stderr)
	}
}

func TestNumberPrecedenceAndChanges(t *testing.T) {
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, ".run"), 0755); err != nil {
		t.Fatal(err)
	}
	add := func(file, name string) {
		t.Helper()
		xml := fmt.Sprintf(`<configuration name="%s" type="Application"><option name="MAIN_CLASS_NAME" value="Demo"/></configuration>`, name)
		if err := os.WriteFile(filepath.Join(root, ".run", file+".run.xml"), []byte(xml), 0644); err != nil {
			t.Fatal(err)
		}
	}
	out, _ := invoke(t, 0, "list", "--root", root)
	if !strings.Contains(out, "No shared configurations") || !strings.Contains(out, "--root") {
		t.Fatal(out)
	}
	show := func(query string) string { return jsonCommand(t, 0, "show", query, "--root", root) }
	add("b", "My App")
	add("c", "0")
	add("d", "99")
	if show("000") != show("My App") || show("0") == show("intellij:.run/c.run.xml#0") {
		t.Fatal("numeric name shadowed index")
	}
	jsonCommand(t, 3, "show", "99", "--root", root)
	add("a", "New")
	if show("0") != show("New") || show("1") != show("intellij:.run/b.run.xml#0") {
		t.Fatal("inventory changes must renumber selectors without changing existing IDs")
	}
}

func TestUsageAndHelp(t *testing.T) {
	for _, command := range commands {
		out, stderr := invoke(t, 0, command, "--help", "--root", filepath.Join(t.TempDir(), "missing"))
		long, _ := invoke(t, 0, "help", command)
		short, _ := invoke(t, 0, command, "-h")
		if out != long || short != long || !strings.Contains(long, "runs "+command) && command != "help" || stderr != "" {
			t.Fatalf("%s: %q, %q, %q", command, out, long, short)
		}
	}
	for _, command := range []string{"show", "run", "debug"} {
		_, stderr := invoke(t, 2, command)
		if !strings.Contains(stderr, "runs "+command+" 0") || !strings.Contains(stderr, "runs list") {
			t.Fatal(stderr)
		}
		_, stderr = invoke(t, 2, command, "My", "App")
		if !strings.Contains(stderr, `"My App"`) || !strings.Contains(stderr, command+" --help") {
			t.Fatal(stderr)
		}
		jsonCommand(t, 2, command)
	}
	jsonCommand(t, 0, "show", "--help")
	jsonCommand(t, 2, "completion", "bash")
	invoke(t, 2, "completion", "fish")
	invoke(t, 2, "help", "unknown")
}

func TestConfirmationSummary(t *testing.T) {
	// A recording wrapper stands in for Gradle. Declined launches must
	// leave it untouched.
	dir := t.TempDir()
	xml, err := os.ReadFile(filepath.Join("..", "..", "testdata", "gradle-java", ".run", "Example.run.xml"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ".run"), 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, "work dir"), 0755); err != nil {
		t.Fatal(err)
	}
	wrapper, script := "gradlew", "#!/bin/sh\ntouch marker\n"
	if runtime.GOOS == "windows" {
		wrapper, script = "gradlew.bat", "@echo invoked>marker\r\n"
	}
	for path, content := range map[string]string{"settings.gradle": "", ".run/Example.run.xml": string(xml), wrapper: script} {
		if err := os.WriteFile(filepath.Join(dir, path), []byte(content), 0755); err != nil {
			t.Fatal(err)
		}
	}
	t.Chdir(dir)
	_, stderr := invoke(t, 2, "run", "0")
	if !strings.Contains(stderr, `[0] "Example"`) || !strings.Contains(stderr, "--batch before any --") {
		t.Fatal(stderr)
	}
	asked := answer(t, false)
	_, stderr = invoke(t, 1, "run", "0", "--module", ":", "--", "--token", "secret", "two words", "-DB_PASSWORD", "secret")
	for _, part := range []string{"Run [0] Example  ·  Application  ·  intellij:.run/Example.run.xml#0", "Gradle finds project :, builds its main classes, resolves the main runtime classpath and selects Java",
		wrapper, "<java selected by Gradle> '-Dmode=local demo' -cp <main runtime classpath> example.Main --message 'hello world' ''", "--token '<redacted>' 'two words'",
		string(filepath.Separator) + "work dir\n", "Environment  inherited, sets APP_ENV", "Cancelled"} {
		if !strings.Contains(stderr, part) {
			t.Errorf("missing %q in\n%s", part, stderr)
		}
	}
	if strings.Contains(stderr, "secret") || strings.Contains(stderr, "development") || len(*asked) != 1 {
		t.Fatal(stderr)
	}
	_, stderr = invoke(t, 1, "debug", "0", "--port", "5123", "--no-suspend")
	if (*asked)[1] != "Debug? [Y/n] " || !strings.Contains(stderr, "Debug [0] Example") || !strings.Contains(stderr, "-agentlib:jdwp=transport=dt_socket,server=y,suspend=n,address=127.0.0.1:5123") ||
		!strings.Contains(stderr, "hostname=127.0.0.1,port=5123") || strings.Contains(stderr, "waits for a debugger") {
		t.Fatal(stderr)
	}
	if _, err := os.Stat("marker"); !os.IsNotExist(err) {
		t.Fatal("a declined launch ran the wrapper")
	}
	answer(t, true)
	invoke(t, 5, "run", "0")
	if _, err := os.Stat("marker"); err != nil {
		t.Fatal("a confirmed launch did not run the wrapper", err)
	}
}

func TestQuoteArg(t *testing.T) {
	for in, want := range map[string]string{"plain-1.0:a=b,c": "plain-1.0:a=b,c", "": "''", "two words": "'two words'", "a\nb": `"a\nb"`, "ü": "ü"} {
		if got := quoteArg(in); got != want {
			t.Errorf("%q => %q, want %q", in, got, want)
		}
	}
	want := `'it'\''s'`
	if runtime.GOOS == "windows" {
		want = `'it''s'`
	}
	if got := quoteArg("it's"); got != want {
		t.Fatal(got)
	}
}

func TestCompletion(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "intellij")
	for _, tc := range []struct {
		words         []string
		want, exclude string
	}{
		{[]string{"sh"}, "show", "run"},
		{[]string{"show", "--"}, "--json", "--batch"},
		{[]string{"run", "0", "--"}, "--batch", "--json"},
		{[]string{"run", "0", "--"}, "--module", "--quiet"},
		{[]string{"run", "0", "--batch", "--"}, "--quiet", "--batch"},
		{[]string{"debug", "0", "--"}, "--port", "--json"},
		{[]string{"run", "--root", filepath.Join("..", "..", "testdata", "maven"), "0", "--"}, "--batch", "--module"},
		{[]string{"completion", "z"}, "zsh", "bash"},
		{[]string{"p"}, "", "plan"},
		{[]string{"--root", root, "run", ""}, "0", "Duplicate"},
		{[]string{"show", "--root", root, "intellij:"}, "intellij:.run/duplicate.run.xml#1", "Tests"},
		{[]string{"run", "0", "--", ""}, "", "--batch"},
	} {
		out, stderr := invoke(t, 0, append([]string{"__complete"}, tc.words...)...)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if stderr != "" || !slices.Contains(lines, tc.want) || slices.Contains(lines, tc.exclude) {
			t.Errorf("%q => %q, %q", tc.words, out, stderr)
		}
	}
}
