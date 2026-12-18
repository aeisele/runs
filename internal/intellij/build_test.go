package intellij

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/model"
)

func sharedFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "testdata", path))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func buildSpec(t *testing.T, xml string) model.RunSpec {
	t.Helper()
	specs, d := Decode(filepath.Join(t.TempDir(), "project with spaces"), "/home/example", "only.xml", []byte(xml))
	if d != nil || len(specs) != 1 {
		t.Fatalf("invalid fixture: %v", d)
	}
	return specs[0]
}

const gradleFile = "gradle-tasks/.run/Record.run.xml"
const mavenFile = "maven/.idea/runConfigurations/Resources.xml"

func TestGradleTasks(t *testing.T) {
	xml := strings.Replace(sharedFile(t, gradleFile), "</ExternalSystemSettings>", `<option name="passParentEnvs" value="false"/></ExternalSystemSettings>`, 1)
	s := buildSpec(t, xml)
	b := s.Build
	if s.Status != model.Supported || s.Kind != "gradle" || b.InheritEnv || b.Env["BUILD_MODE"] != "configured" ||
		b.WorkingDir != s.ProjectRoot || !slices.Equal(b.Args(), []string{"clean", "record", "--quiet", "-Pmessage=two words"}) {
		t.Fatalf("unexpected Gradle settings: %+v %+v", b, s.Diagnostics)
	}
}

func TestMavenGoals(t *testing.T) {
	xml := strings.Replace(sharedFile(t, mavenFile), `<entry key="demo" value="true"/>`, `<entry key="demo" value="true"/><entry key="skip" value="false"/>`, 1)
	s := buildSpec(t, xml)
	b := s.Build
	if s.Status != model.Supported || s.Kind != "maven" || !b.InheritEnv || b.Env["BUILD_MODE"] != "configured" ||
		b.WorkingDir != s.ProjectRoot || !slices.Equal(b.Args(), []string{"-Dmessage=two words", "-B", "-q", "-f", "pom.xml", "-Pdemo,!skip", "validate", "process-resources"}) {
		t.Fatalf("unexpected Maven settings: %+v %+v", b, s.Diagnostics)
	}
}

func TestBuildBlockers(t *testing.T) {
	for _, tc := range []struct{ path, from, to string }{
		{gradleFile, `<option value="clean"/><option value="record"/>`, `<option value="--offline"/>`},
		{gradleFile, `name="vmOptions"`, `name="vmOptions" value="-Xmx2g"`},
		{gradleFile, `name="scriptParameters"`, `name="unknown"`},
		{gradleFile, `<RunAsTest>false`, `<RunAsTest>true`},
		{gradleFile, `<option value="clean"/>`, `<option value="clean" extension="custom"/>`},
		{gradleFile, `value="$PROJECT_DIR$"`, `value="$UNKNOWN$"`},
		{gradleFile, `externalProjectPath`, `unknownPath`},
		{mavenFile, `<option value="validate"/><option value="process-resources"/>`, `<option value="-pl"/><option value="module"/>`},
		{mavenFile, `name="resolveToWorkspace" value="false"`, `name="resolveToWorkspace" value="true"`},
		{mavenFile, `<option name="myGeneralSettings"/>`, `<option name="myGeneralSettings"><MavenGeneralSettings/></option>`},
		{mavenFile, `<option name="passParentEnv"`, `<option name="jreName" value="custom"/><option name="passParentEnv"`},
		{mavenFile, `<method v="2"/>`, `<method v="2"><option name="Make" enabled="true"/></method>`},
		{mavenFile, `<entry key="demo" value="true"/>`, `<entry key="demo" value="on"/>`},
	} {
		s := buildSpec(t, strings.Replace(sharedFile(t, tc.path), tc.from, tc.to, 1))
		if (s.Status != model.Unsupported && s.Status != model.Invalid) || len(s.Diagnostics) == 0 {
			t.Errorf("accepted modification %q to %q", tc.from, tc.to)
		}
	}
}
