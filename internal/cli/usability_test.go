package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"testing"

	"runs/internal/model"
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
	plan := jsonCommand(t, 4, "plan", "2", "--root", root)
	if !strings.Contains(plan, `"configurationIndex":2`) || !strings.Contains(plan, ids[2]) || !strings.Contains(plan, "JUnit") {
		t.Fatal(plan)
	}
	for _, query := range []string{"3", strings.Repeat("9", 100)} {
		if doc := jsonCommand(t, 3, "show", query, "--root", root); !strings.Contains(doc, "E_INDEX_OUT_OF_RANGE") || !strings.Contains(doc, "0 through 2") {
			t.Fatal(doc)
		}
	}
	_, stderr := invoke(t, 4, "run", "2", "--trust", "--root", root)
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
	for _, command := range []string{"show", "plan", "run"} {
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

func TestUntrustedRetry(t *testing.T) {
	exe := "./my tools/runs"
	want := "'./my tools/runs' run 0 --trust --root 'Kate'\\''s project'"
	if runtime.GOOS == "windows" {
		exe = `C:\my tools\runs.exe`
		want = `& 'C:\my tools\runs.exe' run 0 --trust --root 'Kate''s project'`
	}
	if hint := retryHint(options{target: "0", root: "Kate's project"}, exe); !strings.HasSuffix(hint, want) {
		t.Fatal(hint)
	}
	root := filepath.Join("..", "..", "testdata", "gradle-java")
	_, stderr := invoke(t, 6, "--root", root, "run", "0", "--module", ":")
	for _, part := range []string{`Selected [0] "Example"`, "runs run 0 --trust --root", "--module :"} {
		if !strings.Contains(stderr, part) {
			t.Fatal(stderr)
		}
	}
	_, stderr = invoke(t, 6, "--root", root, "run", "0", "--", "--trust", "secret")
	if strings.Contains(stderr, "secret") || !strings.Contains(stderr, "--trust immediately before --") {
		t.Fatal(stderr)
	}
}

func TestPicker(t *testing.T) {
	var r inventory
	for i := 0; i < 12; i++ {
		r.Configurations = append(r.Configurations, model.Summary{Index: i, Name: fmt.Sprintf("Server %d", i), Source: "file.xml", Kind: "application", Status: model.Deferred})
	}
	for _, tc := range []struct{ command, input, action, index string }{
		{"", "/sErVer 11\n0\np 11\n", "plan", "11"},
		{"", "n\nb\nr 1\n", "run", "1"},
		{"", "/none\n/\n0\n", "show", "0"},
		{"show", "r 1\n2\n", "show", "2"},
		{"run", "/server 5\n5\n", "run", "5"},
		{"run", "q\n", "", ""},
		{"show", "\n", "", ""},
		{"", "/none\n", "", ""},
	} {
		in := strings.NewReader(tc.input)
		var out bytes.Buffer
		action, query, ok := choose(context.Background(), in, &out, r, tc.command)
		if action != tc.action || query != tc.index || ok != (tc.action != "") || !strings.Contains(out.String(), "file.xml") || !strings.Contains(out.String(), "needs resolution") {
			t.Errorf("%+v => %s %s %t %s", tc, action, query, ok, out.String())
		}
	}
	in := strings.NewReader("0\nchild input")
	choose(context.Background(), in, &bytes.Buffer{}, r, "run")
	if in.Len() != len("child input") {
		t.Fatal("menu consumed child stdin")
	}
}

func TestCompletion(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "intellij")
	for _, tc := range []struct {
		words         []string
		want, exclude string
	}{
		{[]string{"sh"}, "show", "run"},
		{[]string{"show", "--"}, "--json", "--trust"},
		{[]string{"run", "0", "--"}, "--trust", "--json"},
		{[]string{"run", "0", "--trust", "--"}, "--module", "--trust"},
		{[]string{"run", "--root", filepath.Join("..", "..", "testdata", "maven"), "0", "--"}, "--trust", "--module"},
		{[]string{"completion", "z"}, "zsh", "bash"},
		{[]string{"--root", root, "plan", ""}, "0", "Duplicate"},
		{[]string{"show", "--root", root, "intellij:"}, "intellij:.run/duplicate.run.xml#1", "Tests"},
		{[]string{"run", "0", "--", ""}, "", "--trust"},
	} {
		out, stderr := invoke(t, 0, append([]string{"__complete"}, tc.words...)...)
		lines := strings.Split(strings.TrimSpace(out), "\n")
		if stderr != "" || !slices.Contains(lines, tc.want) || slices.Contains(lines, tc.exclude) {
			t.Errorf("%q => %q, %q", tc.words, out, stderr)
		}
	}
}
