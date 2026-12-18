package intellij

import (
	"github.com/aeisele/runs/internal/model"
	"strings"
	"testing"
)

func TestJUnitSelectors(t *testing.T) {
	const header = `<configuration name="Demo" type="JUnit" factoryName="JUnit">
       <module name="suite.test"/>
       <option name="MAIN_CLASS_NAME" value="org.example.Suite"/>
       <option name="PACKAGE_NAME" value="org.example"/>
       <option name="VM_PARAMETERS" value="-ea"/>
       <option name="PASS_PARENT_ENVS" value="false"/>
       <method v="2"/>`
	const method = `<option name="METHOD_NAME" value="one"/>`
	for _, tc := range []struct{ selector, extra, status string }{
		{"method", method, model.Deferred},
		{"class", `<option name="TEST_SEARCH_SCOPE"><value defaultName="singleModule"/></option>`, model.Deferred},
		{"class", method, model.Invalid},
		{"method", "", model.Invalid},
		{"method", strings.Replace(method, "one", "*", 1), model.Invalid},
		{"method", strings.Replace(method, "one", "one(int)", 1), model.Invalid},
		{"pattern", "", model.Unsupported},
		{"package", "", model.Unsupported},
		{"class", `<option name="TEST_SEARCH_SCOPE"><value defaultName="wholeProject"/></option>`, model.Unsupported},
		{"class", `<option name="PROGRAM_PARAMETERS" value="other"/>`, model.Unsupported},
		{"class", `<option name="FORK_MODE" value="method"/>`, model.Unsupported},
		{"class", `<patterns><pattern testClass=".*"/></patterns>`, model.Unsupported},
		{"class", `<option name="REPEAT_COUNT" value="2"/>`, model.Unsupported},
	} {
		xml := header + `<option name="TEST_OBJECT" value="` + tc.selector + `"/>` + tc.extra + `</configuration>`
		specs, d := Decode(t.TempDir(), "", ".run/tests.run.xml", []byte(xml))
		if d != nil || len(specs) != 1 {
			t.Fatal(d)
		}
		s := specs[0]
		if s.Status != tc.status || s.Kind != "junit" || s.JUnit.Selector != tc.selector || s.JUnit.Class != "org.example.Suite" || s.JUnit.Module != "suite.test" || s.Application.InheritEnv || s.Application.Build || s.Application.VMArgs[0] != "-ea" {
			t.Fatalf("%+v => %+v", tc, s)
		}
	}
}
