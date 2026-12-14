package intellij

import (
	"slices"
	"strings"
	"testing"

	"runs/internal/model"
)

func decodeBoot(t *testing.T, settings string) model.RunSpec {
	t.Helper()
	data := `<configuration name="Demo" type="SpringBootApplicationConfigurationType" factoryName="Spring Boot">
        <option name="SPRING_BOOT_MAIN_CLASS" value="example.ServerKt"/>` + settings + `</configuration>`
	specs, d := Decode(t.TempDir(), "/home/test", "boot.xml", []byte(data))
	if d != nil || len(specs) != 1 {
		t.Fatal(d)
	}
	return specs[0]
}

func TestSpringDefaults(t *testing.T) {
	for _, field := range []string{"", `<option name="ACTIVE_PROFILES"/>`, `<option name="ACTIVE_PROFILES" value=""/>`} {
		s := decodeBoot(t, field)
		app := s.Application
		if s.Status != model.Deferred || s.Kind != "spring_boot" || app.MainClass != "example.ServerKt" ||
			!app.SpringBoot.IncludeProvided || !app.SpringBoot.JMX || !app.SpringBoot.Optimize ||
			!slices.Equal(app.VMArgs, []string{"-XX:TieredStopAtLevel=1", "-noverify", "-Dcom.sun.management.jmxremote", "-Dspring.jmx.enabled=true", "-DSpring.liveBeansView.mbeanDomain", "-Dspring.application.admin.enabled=true", "-Dmanagement.endpoints.jmx.exposure.include=*"}) {
			t.Fatalf("unexpected defaults: %+v %+v", app, s.Diagnostics)
		}
	}
}

func TestSpringProperties(t *testing.T) {
	s := decodeBoot(t, `
        <option name="ACTIVE_PROFILES" value="a,b"/>
        <option name="DEBUG_MODE" value="true"/>
        <option name="ENABLE_LAUNCH_OPTIMIZATION" value="false"/>
        <option name="ENABLE_JMX_AGENT" value="false"/>
        <option name="INCLUDE_PROVIDED_SCOPE" value="false"/>
        <additionalParameters>
          <param><option name="enabled" value="true"/><option name="name" value="demo.key"/><option name="value" value="two words"/></param>
          <param><option name="enabled" value="true"/><option name="name" value="demo.empty"/><option name="value" value=""/></param>
          <param><option name="enabled" value="false"/><option name="name" value="demo.skip"/><option name="value" value="no"/></param>
        </additionalParameters>
        <module name="server.main"/>
        <option name="VM_PARAMETERS" value="-Xmx1g"/>
        <option name="PROGRAM_PARAMETERS" value="--spring.profiles.active=cli"/>
        <envs><env name="SPRING_PROFILES_ACTIVE" value="env"/></envs>`)
	app := s.Application
	if s.Status != model.Deferred || app.SpringBoot.IncludeProvided || app.Module != "server.main" ||
		app.Env["SPRING_PROFILES_ACTIVE"] != "env" || !slices.Equal(app.ProgramArgs, []string{"--spring.profiles.active=cli"}) ||
		!slices.Equal(app.VMArgs, []string{"-Xmx1g", "-Dspring.profiles.active=a,b", "-Ddebug", "-Ddemo.key=two words", "-Ddemo.empty="}) ||
		!slices.Equal(app.SpringBoot.Generated, []model.OptionSource{{Index: 1, Field: "ACTIVE_PROFILES"}, {Index: 2, Field: "DEBUG_MODE"}, {Index: 3, Field: "additionalParameters"}, {Index: 4, Field: "additionalParameters"}}) {
		t.Fatalf("unexpected settings %+v %+v", app, s.Diagnostics)
	}
}

func TestSpringBlockers(t *testing.T) {
	for _, field := range []string{
		`<option name="VM_PARAMETERS" value="-Dspring.profiles.active=two"/><option name="ACTIVE_PROFILES" value="one"/>`,
		`<option name="VM_PARAMETERS" value="-Dspring.jmx.enabled=false"/>`,
		`<option name="ENABLE_LAUNCH_OPTIMIZATION" value="sometimes"/>`,
		`<option name="ACTIVE_PROFILES" value="$UNKNOWN$"/>`,
		`<option name="MAIN_CLASS_NAME" value="Other"/>`,
		`<option name="UPDATE_ACTION_UPDATE_POLICY" value="restart"/>`,
		`<additionalParameters><param><option name="name" value="app.port"/></param></additionalParameters>`,
		`<additionalParameters><param><option name="enabled" value="true"/><option name="name" value="java.class.path"/><option name="value" value="bad"/></param></additionalParameters>`,
	} {
		s := decodeBoot(t, field)
		if s.Status == model.Deferred || len(s.Diagnostics) == 0 || strings.TrimSpace(s.Diagnostics[0].Field) == "" {
			t.Errorf("did not diagnose %q", field)
		}
	}
}
