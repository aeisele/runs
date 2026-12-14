package intellij

import (
	"regexp"
	"strings"

	"runs/internal/model"
)

type springOptions struct {
	profiles   string
	debug      bool
	properties []string
}

func (a *adapter) springOption(n *node, s *springOptions) bool {
	field, value := n.attrs["name"], n.attrs["value"]
	boot := a.Application.SpringBoot
	switch field {
	case "ACTIVE_PROFILES":
		if strings.TrimSpace(value) != "" {
			s.profiles = a.expand(field, value)
		}
	case "ENABLE_LAUNCH_OPTIMIZATION":
		boot.Optimize = a.boolean(field, value)
	case "ENABLE_JMX_AGENT":
		boot.JMX = a.boolean(field, value)
	case "INCLUDE_PROVIDED_SCOPE":
		boot.IncludeProvided = a.boolean(field, value)
	case "DEBUG_MODE":
		s.debug = a.boolean(field, value)
	default:
		return false
	}
	return true
}

var propertyName = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.\[\]-]*$`)

// IntelliJ serializes the "Override configuration properties" table as
// additionalParameters/param, with name, value and enabled option children.
func (a *adapter) springProperties(n *node) []string {
	a.check(n, true)
	var props []string
	for _, p := range n.children {
		if p.name != "param" {
			a.unsupported("additionalParameters/" + p.name)
			continue
		}
		a.check(p, true)
		values := map[string]string{}
		for _, c := range p.children {
			key := c.attrs["name"]
			if c.name != "option" || (key != "enabled" && key != "name" && key != "value") {
				a.unsupported("additionalParameters/param")
				continue
			}
			a.check(c, false, "name", "value")
			if _, dup := values[key]; dup || !c.present("value") {
				a.invalid("additionalParameters/"+key, "Specify each property field once with a value.")
			}
			values[key] = c.attrs["value"]
		}
		if !a.boolean("additionalParameters/enabled", values["enabled"]) {
			continue
		}
		key := values["name"]
		value, ok := values["value"]
		if !propertyName.MatchString(key) || !ok || !supportedVM("-D"+key+"=") {
			a.invalid("additionalParameters", "Use an explicit property name and value without classpath or module overrides.")
			continue
		}
		props = append(props, "-D"+key+"="+a.expand("additionalParameters", value))
	}
	return props
}

func (a *adapter) springVM(s springOptions) {
	app := a.Application
	boot := app.SpringBoot
	for _, key := range []string{"ENABLE_LAUNCH_OPTIMIZATION", "ENABLE_JMX_AGENT", "INCLUDE_PROVIDED_SCOPE"} {
		if !a.seen["option."+key] {
			app.Defaulted = append(app.Defaulted, key)
		}
	}
	keys := map[string]bool{}
	for _, arg := range app.VMArgs {
		k, _, _ := strings.Cut(arg, "=")
		keys[k] = true
	}
	add := func(field string, args ...string) {
		for _, arg := range args {
			k, _, _ := strings.Cut(arg, "=")
			if keys[k] {
				a.invalid(field, "Remove competing JVM options for the same Spring Boot setting.")
				continue
			}
			keys[k] = true
			boot.Generated = append(boot.Generated, model.OptionSource{Index: len(app.VMArgs), Field: field})
			app.VMArgs = append(app.VMArgs, arg)
		}
	}
	if s.profiles != "" {
		add("ACTIVE_PROFILES", "-Dspring.profiles.active="+s.profiles)
	}
	if s.debug {
		add("DEBUG_MODE", "-Ddebug")
	}
	if boot.Optimize {
		if keys["-Xverify:all"] || keys["-Xverify:remote"] || keys["-XX:-TieredCompilation"] {
			a.invalid("ENABLE_LAUNCH_OPTIMIZATION", "Disable launch optimization or remove incompatible JVM flags.")
		}
		add("ENABLE_LAUNCH_OPTIMIZATION", "-XX:TieredStopAtLevel=1", "-noverify")
	}
	if boot.JMX {
		add("ENABLE_JMX_AGENT", "-Dcom.sun.management.jmxremote", "-Dspring.jmx.enabled=true",
			"-DSpring.liveBeansView.mbeanDomain", "-Dspring.application.admin.enabled=true",
			"-Dmanagement.endpoints.jmx.exposure.include=*")
	}
	add("additionalParameters", s.properties...)
}
