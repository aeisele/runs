package intellij

import (
	"slices"
	"strings"
	"testing"

	"github.com/aeisele/runs/internal/model"
)

func TestEditorAndCoverageMetadata(t *testing.T) {
	const coverage = `<extension name="coverage"><pattern>
        <option name="PATTERN" value="org.example.*"/>
        <option name="ENABLED" value="true"/>
    </pattern></extension>`
	const editor = `<selectedOptions><option name="environmentVariables"/></selectedOptions>`
	s := decodeApp(t, coverage+editor+`<option name="USE_MODULE_PATH" value="false"/><option name="INCLUDE_PROVIDED_SCOPE" value="false"/>`)
	if s.Status != model.Deferred || len(s.Diagnostics) != 0 {
		t.Fatal(s.Diagnostics)
	}
	for _, extra := range []string{
		`<extension name="another"/>`,
		`<extension name="coverage"><pattern><agent/></pattern></extension>`,
		`<extension name="coverage" path="other"/>`,
		`<option name="USE_MODULE_PATH" value="true"/>`,
		`<selectedOptions><option name="environmentVariables" value="other"/></selectedOptions>`,
		`<option name="envFilePaths"><list/></option>`,
	} {
		if spec := decodeApp(t, coverage+extra); spec.Status != model.Unsupported {
			t.Errorf("%s: %v", extra, spec)
		}
	}
}

func TestRepeatedDiagnostic(t *testing.T) {
	spec := decodeApp(t, `<option name="VM_PARAMETERS" value="--module-path foo --module bar"/><option name="PROGRAM_PARAMETERS" value="$UNKNOWN$ $UNKNOWN$"/>`)
	if spec.Status != model.Unsupported || len(spec.Diagnostics) != 2 || spec.Diagnostics[0].Field != "VM_PARAMETERS" || spec.Diagnostics[1].Field != "PROGRAM_PARAMETERS" {
		t.Fatalf("unexpected diagnostics: %+v", spec.Diagnostics)
	}
}

func TestGradleExplicitScriptTask(t *testing.T) {
	xml := strings.Replace(sharedFile(t, gradleFile), `<option value="clean"/><option value="record"/>`, "", 1)
	if s := buildSpec(t, xml); s.Status != model.Invalid {
		t.Fatal("accepted options alone as a task")
	}
	s := buildSpec(t, strings.Replace(xml, "--quiet", "check --quiet", 1))
	if s.Status != model.Supported || !slices.Equal(s.Build.Tasks, []string{"check"}) || !slices.Equal(s.Build.Args(), []string{"check", "--quiet", "-Pmessage=two words"}) {
		t.Fatal(s.Build, s.Diagnostics)
	}
	s = buildSpec(t, strings.Replace(sharedFile(t, gradleFile), "<RunAsTest>false", "<RunAsTest>fa <!-- split -->lse", 1))
	if s.Status != model.Unsupported {
		t.Fatal("accepted ambiguous Gradle control text")
	}
}
