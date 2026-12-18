package intellij

import (
	"regexp"
	"strings"

	"github.com/aeisele/runs/internal/model"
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
	case "ENABLE_LAUNCH_OPTIMIZATION", "ENABLE_JMX_AGENT":
		// These serve IntelliJ itself: faster restarts from the IDE and its
		// Actuator tab. Validate them, but launch without the IDE's flags.
		a.boolean(field, value)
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
		if !propertyName.MatchString(key) || !ok || launchConflict("-D"+key+"=") {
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
	if !a.seen["option.INCLUDE_PROVIDED_SCOPE"] {
		app.Defaulted = append(app.Defaulted, "INCLUDE_PROVIDED_SCOPE")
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
	add("additionalParameters", s.properties...)
}
