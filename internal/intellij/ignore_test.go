package intellij

import (
	"slices"
	"testing"

	"runs/internal/model"
)

func TestJVMOptions(t *testing.T) {
	for _, value := range []string{
		`--add-opens java.base/java.lang=ALL-UNNAMED -XX:+UseZGC`,
		`--add-opens=java.base/java.lang=ALL-UNNAMED --enable-native-access=ALL-UNNAMED`,
		`--add-modules jdk.incubator.vector -Dx=1 --sun-misc-unsafe-memory-access=allow`,
		`-javaagent:agent.jar -ea --enable-preview -Xss4m`,
	} {
		s := decodeApp(t, `<option name="VM_PARAMETERS" value="`+value+`"/>`)
		if want, _ := tokenize(value); s.Status != model.Deferred || !slices.Equal(s.Application.VMArgs, want) {
			t.Errorf("%s: %+v %+v", value, s.Application.VMArgs, s.Diagnostics)
		}
	}
	// These would replace the planned classpath, main class or launch mode.
	for _, value := range []string{`-jar app.jar`, `-m mod/Main`, `-p mods`, `--source 21`, `-version`,
		`--add-opens`, `--add-opens -Dx=1`, `Main`, `-Xmx1g stray`, `-Djdk.module.path=x`, `-Xbootclasspath/a:x`} {
		s := decodeApp(t, `<option name="VM_PARAMETERS" value="`+value+`"/>`)
		if s.Status != model.Unsupported || model.Ignorable(s.Diagnostics) {
			t.Errorf("%s: %+v", value, s.Diagnostics)
		}
	}
}

func TestIgnorableSettings(t *testing.T) {
	for _, tc := range []struct {
		fields    string
		ignorable bool
	}{
		{`<shortenClasspath name="ARGS_FILE"/>`, true},
		{`<option name="SHORTEN_COMMAND_LINE" value="ARGS_FILE"/>`, true},
		{`<method v="2"><option name="RunConfigurationTask" enabled="true"/><option name="Make" enabled="true"/></method>`, true},
		{`<method/>`, true},
		{`<extension name="another"/>`, true},
		{`<option name="VM_PARAMETERS" value="-cp custom"/>`, false},
		{`<option name="PROGRAM_PARAMETERS" value="$FilePath$"/>`, false},
		{`<option name="SHORTEN_COMMAND_LINE" value="X"/><option name="PROGRAM_PARAMETERS" value="$FilePath$"/>`, false},
		{`<option name="SHORTEN_COMMAND_LINE" value="X"/><option name="PASS_PARENT_ENVS" value="yes"/>`, false},
	} {
		s := decodeApp(t, tc.fields)
		if s.Status == model.Deferred || model.Ignorable(s.Diagnostics) != tc.ignorable {
			t.Errorf("%s: %s %+v", tc.fields, s.Status, s.Diagnostics)
		}
	}
	s := decodeApp(t, `<method v="2"><option name="RunConfigurationTask" enabled="true"/><option name="Make" enabled="true"/></method>`)
	if !s.Application.Build || s.Diagnostics[0].Hint != model.IgnoreHint {
		t.Fatal("ignoring an extra step must keep the enabled Make", s.Diagnostics)
	}
	for _, tc := range []struct {
		xml       string
		ignorable bool
	}{
		{`<configuration name="P" type="Plugin"/>`, false},
		{`<configuration name="T" type="JUnit"><option name="TEST_OBJECT" value="pattern"/></configuration>`, false},
		{`<configuration name="T" type="JUnit"><option name="TEST_OBJECT" value="class"/><option name="MAIN_CLASS_NAME" value="a.B"/><option name="FORK_MODE" value="method"/></configuration>`, true},
	} {
		specs, d := Decode(t.TempDir(), "", ".run/x.run.xml", []byte(tc.xml))
		if d != nil || len(specs) != 1 || specs[0].Status != model.Unsupported || model.Ignorable(specs[0].Diagnostics) != tc.ignorable {
			t.Errorf("%s: %+v %+v", tc.xml, specs, d)
		}
	}
}
