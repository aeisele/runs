package intellij

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/model"
)

func TestTokenize(t *testing.T) {
	for _, tc := range []struct {
		input string
		want  []string
	}{
		{"", []string{}},
		{"\tfoo\nbar  ", []string{"foo", "bar"}},
		{`a -Dk="a b" " " "" c"" "d"e`, []string{"a", "-Dk=a b", " ", "", "c", "de"}},
		{`"C:\Program Files\Java" C:\Users\me\ \\server\file`, []string{`C:\Program Files\Java`, `C:\Users\me\`, `\\server\file`}},
		{`"say \"hello\"" \"test\"`, []string{`say "hello"`, `"test"`}},
		{`* $HOME $(date) 'a b'`, []string{"*", "$HOME", "$(date)", "'a", "b'"}},
		{`"broken`, nil},
		{`"ends with \"`, nil},
	} {
		got, err := tokenize(tc.input)
		if (err != nil) != (tc.want == nil) || !slices.Equal(got, tc.want) {
			t.Errorf("%q => %q, %v; want %q", tc.input, got, err, tc.want)
		}
	}
}

func decodeApp(t *testing.T, fields string) model.RunSpec {
	t.Helper()
	data := `<configuration name="Demo" type="Application"><option name="MAIN_CLASS_NAME" value="org.example.MainKt"/>` + fields + `</configuration>`
	specs, d := Decode(filepath.Join(t.TempDir(), "with spaces"), "/home/with spaces", ".run/demo.run.xml", []byte(data))
	if d != nil || len(specs) != 1 {
		t.Fatalf("decode: %+v", d)
	}
	return specs[0]
}

func TestApplication(t *testing.T) {
	s := decodeApp(t, `
        <module name="example.main"/>
        <option name="WORKING_DIRECTORY" value="dir"/>
        <option name="VM_PARAMETERS" value='-Dpath=$PROJECT_DIR$ -Xmx1g'/>
        <option name="PROGRAM_PARAMETERS" value='--home=$USER_HOME$ ""'/>
        <option name="PASS_PARENT_ENVS" value="false"/>
        <option name="ALTERNATIVE_JRE_PATH_ENABLED" value="true"/>
        <option name="ALTERNATIVE_JRE_PATH" value="$PROJECT_DIR$/jdk"/>
        <envs><env name="X" value="secret-$PROJECT_DIR$"/><env name="Y" value=""/></envs>
        <method v="2"><option name="Make" enabled="true"/><option name="External" enabled="false"/></method>`)
	app := s.Application
	if s.Status != model.Deferred || !app.Build || app.InheritEnv || app.MainClass != "org.example.MainKt" ||
		app.WorkingDir != filepath.Join(s.ProjectRoot, "dir") || app.Module != "example.main" || app.JDK.Home != s.ProjectRoot+"/jdk" ||
		app.Env["X"] != "secret-"+s.ProjectRoot || len(app.Env) != 2 || len(app.Defaulted) != 0 ||
		!slices.Equal(app.VMArgs, []string{"-Dpath=" + s.ProjectRoot, "-Xmx1g"}) ||
		!slices.Equal(app.ProgramArgs, []string{"--home=/home/with spaces", ""}) {
		t.Fatalf("unexpected normalized configuration %+v, diagnostics %+v", app, s.Diagnostics)
	}
	output, err := json.Marshal(s)
	if err != nil || strings.Contains(string(output), "secret") || !strings.Contains(string(output), "redacted") {
		t.Fatal(string(output), err)
	}
}

func TestDefaultsAndBeforeSteps(t *testing.T) {
	for _, tc := range []struct {
		method string
		build  bool
	}{
		{"", true},
		{`<method v="2"/>`, false},
		{`<method v="2"><option name="Make" enabled="false"/></method>`, false},
		{`<method v="2"><option name="Make" enabled="true"/></method>`, true},
	} {
		s := decodeApp(t, tc.method)
		app := s.Application
		if s.Status != model.Deferred || app.Build != tc.build || !app.InheritEnv || app.WorkingDir != s.ProjectRoot || !slices.Contains(app.Defaulted, "workingDir") {
			t.Errorf("%s => %+v", tc.method, app)
		}
	}
}

func TestBlockingSettings(t *testing.T) {
	for _, tc := range []struct{ fields, code string }{
		{`<option name="PROGRAM_PARAMETERS" value='"open'/>`, "E_INVALID_ARGUMENTS"},
		{`<option name="PROGRAM_PARAMETERS" value="$FilePath$"/>`, "E_UNKNOWN_MACRO"},
		{`<option name="WORKING_DIRECTORY" value="$MODULE_DIR$"/>`, "E_UNKNOWN_MACRO"},
		{`<envs><env name="TOKEN" value="hidden$NOPE$"/></envs>`, "E_UNKNOWN_MACRO"},
		{`<option name="VM_PARAMETERS" value="-Dtoken=${TOKEN}"/>`, "E_UNKNOWN_MACRO"},
		{`<method/>`, "E_UNSUPPORTED_BEFORE_STEP"},
		{`<method v="2"><option name="Make" enabled="true"/><option name="Make" enabled="false"/></method>`, "E_INVALID_FIELD"},
		{`<method v="2"><option name="RunConfigurationTask" enabled="true"/></method>`, "E_UNSUPPORTED_BEFORE_STEP"},
		{`<method v="2"><option name="Make" enabled="true" ignoreErrors="true"/></method>`, "E_UNSUPPORTED_FIELD"},
		{`<module name="app" classpath="custom"/>`, "E_UNSUPPORTED_FIELD"},
		{`<module name="app"/><module name="other"/>`, "E_INVALID_FIELD"},
		{`<classpathModifications/>`, "E_UNSUPPORTED_FIELD"},
		{`<option name="INCLUDE_PROVIDED_SCOPE" value="true"/>`, "E_UNSUPPORTED_FIELD"},
		{`<option name="PASS_PARENT_ENVS" value="yes"/>`, "E_INVALID_FIELD"},
		{`<option name="ALTERNATIVE_JRE_PATH_ENABLED" value="true"/>`, "E_INVALID_FIELD"},
		{`<envs><env name="X" value="a"/><env name="X" value="b"/></envs>`, "E_INVALID_FIELD"},
		{`<envs><env name="BAD=KEY" value="hidden"/></envs>`, "E_INVALID_FIELD"},
		{`<option name="VM_PARAMETERS" value="-cp custom"/>`, "E_UNSUPPORTED_FIELD"},
		{`<option name="VM_PARAMETERS" value="-Djava.class.path=custom"/>`, "E_UNSUPPORTED_FIELD"},
		{`<option name="VM_PARAMETERS" value="--module-path=mods"/>`, "E_UNSUPPORTED_FIELD"},
		{`<option name="VM_PARAMETERS" value="@file"/>`, "E_UNSUPPORTED_FIELD"},
	} {
		s := decodeApp(t, tc.fields)
		if s.Status == model.Deferred || len(s.Diagnostics) == 0 || s.Diagnostics[0].Code != tc.code {
			t.Errorf("%s: %+v", tc.fields, s)
		}
		data, _ := json.Marshal(s)
		if strings.Contains(string(data), "hidden") {
			t.Error("exposed environment value")
		}
	}
}

func TestExtensionTextDoesNotHideSiblings(t *testing.T) {
	data := `<component>
		<configuration name="Extension" type="Plugin"><script>text</script></configuration>
		<configuration name="App" type="Application"><option name="MAIN_CLASS_NAME" value="Main">extra</option></configuration>
		<configuration name="Other" type="Application"><option name="MAIN_CLASS_NAME" value="$UNKNOWN$"/></configuration>
	</component>`
	specs, d := Decode("", "", "example", []byte(data))
	if d != nil || len(specs) != 3 || specs[0].Status != model.Unsupported ||
		specs[1].Status != model.Unsupported || specs[2].Status != model.Unsupported {
		t.Fatalf("unexpected result %+v, %+v", specs, d)
	}
}

func TestMalformed(t *testing.T) {
	if _, err := parse([]byte("\ufeff<?xml version=\"1.0\"?><configuration/>"), false); err != nil {
		t.Fatalf("UTF-8 BOM: %v", err)
	}
	for _, data := range []string{"", "<configuration>", `<configuration/><configuration/>`,
		`<configuration name="A" name="B"/>`, `<configuration/>trailing`,
		`<!DOCTYPE configuration><configuration/>`, `<configuration xmlns="foreign"/>`,
		strings.Repeat("<a>", 100) + strings.Repeat("</a>", 100)} {
		_, d := Decode("", "", "example", []byte(data))
		if d == nil || d.Code != "E_INVALID_XML" {
			t.Errorf("accepted %q", data)
		}
	}
}
