// Package intellij adapts the supported subset of shared Application XML.
package intellij

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"runs/internal/model"
)

func Decode(root, home, path string, data []byte) ([]model.RunSpec, *model.Diagnostic) {
	configs, err := parse(data)
	if err != nil {
		d := model.Error("E_INVALID_XML", "Malformed or unsupported shared XML document.", "Use a ProjectRunConfigurationManager component with configuration elements.")
		d.Source = path
		return nil, &d
	}
	var specs []model.RunSpec
	for i, n := range configs {
		a := adapter{home: home, seen: map[string]bool{}}
		a.ProjectRoot = root
		a.Summary = model.Summary{
			ID: fmt.Sprintf("intellij:%s#%d", path, i), Name: n.attrs["name"],
			Kind: "unknown", Type: n.attrs["type"], Format: "intellij", Source: path,
			Status: model.Deferred, Diagnostics: []model.Diagnostic{},
		}
		if !n.nonempty("name") || !n.nonempty("type") {
			a.invalid("configuration", "Provide a display name and configuration type.")
		}
		if a.Type != "Application" {
			switch a.Type {
			case "GradleRunConfiguration":
				a.Kind = "gradle"
			case "MavenRunConfiguration":
				a.Kind = "maven"
			}
			a.block(model.Unsupported, "E_UNSUPPORTED_TYPE", "type", "Only IntelliJ Application configurations can launch in this version.")
		} else {
			a.Kind = "application"
			a.application(n)
		}
		specs = append(specs, a.RunSpec)
	}
	return specs, nil
}

type adapter struct {
	model.RunSpec
	home string
	seen map[string]bool
}

func (a *adapter) block(status, code, field, message string) {
	d := model.Error(code, message, "")
	d.Source = a.Source
	d.Field = field
	a.Diagnostics = append(a.Diagnostics, d)
	if a.Status != model.Invalid {
		a.Status = status
	}
}

func (a *adapter) invalid(field, why string) {
	a.block(model.Invalid, "E_INVALID_FIELD", field, why)
}

func (a *adapter) unsupported(field string) {
	a.block(model.Unsupported, "E_UNSUPPORTED_FIELD", field, "Remove the unsupported setting or use IntelliJ to run it.")
}

func (a *adapter) check(n *node, container bool, allowed ...string) {
	if n.hasText {
		a.unsupported(n.name + " text")
	}
	for _, k := range slices.Sorted(maps.Keys(n.attrs)) {
		if !slices.Contains(allowed, k) {
			a.unsupported(n.name + "@" + k)
		}
	}
	if !container && len(n.children) > 0 {
		a.unsupported(n.name + "/" + n.children[0].name)
	}
}

func (a *adapter) once(key string) bool {
	if a.seen[key] {
		a.invalid(key, "Remove duplicate settings.")
		return false
	}
	a.seen[key] = true
	return true
}

func (a *adapter) expand(field, s string) string {
	v, ok := expand(s, a.ProjectRoot, a.home)
	if !ok {
		a.block(model.Unsupported, "E_UNKNOWN_MACRO", field, "Use only $PROJECT_DIR$ and $USER_HOME$ static macros.")
	}
	return v
}

func (a *adapter) args(field, s string) []string {
	args, err := tokenize(s)
	if err != nil {
		a.block(model.Invalid, "E_INVALID_ARGUMENTS", field, "Close double quotes and escape literal quotes with a backslash.")
		return []string{}
	}
	for i, arg := range args {
		args[i] = a.expand(field, arg)
		if field == "VM_PARAMETERS" && !supportedVM(args[i]) {
			a.block(model.Unsupported, "E_UNSUPPORTED_FIELD", field, "Use self-contained JVM options without classpath, module or launcher overrides.")
		}
	}
	return args
}

func (a *adapter) boolean(field, value string) bool {
	if value != "true" && value != "false" {
		a.invalid(field, "Specify true or false.")
	}
	return value == "true"
}

var mainClass = regexp.MustCompile(`^[\pL_$][\pL\pN_$]*(\.[\pL_$][\pL\pN_$]*)*$`)

func (a *adapter) application(n *node) {
	app := &model.Application{
		VMArgs: []string{}, ProgramArgs: []string{}, Env: model.Environment{},
		Build: true, InheritEnv: true, WorkingDir: a.ProjectRoot,
		JDK: model.JDK{Source: "gradle_toolchain", Deferred: true}, Defaulted: []string{},
	}
	a.Application = app
	a.check(n, true, "name", "type", "factoryName", "default", "nameIsGenerated", "folderName")
	if n.present("factoryName") && n.attrs["factoryName"] != "Application" {
		a.unsupported("factoryName")
	}
	if n.present("default") && n.attrs["default"] != "false" {
		a.unsupported("default")
	}
	var jre string
	var useJRE bool
	for _, c := range n.children {
		if c.name != "option" && !a.once(c.name) {
			continue
		}
		switch c.name {
		case "module":
			a.check(c, false, "name")
			app.Module = a.expand("module", c.attrs["name"])
			if !c.nonempty("name") {
				a.invalid("module", "Provide a module name or omit the module element.")
			}
		case "envs":
			a.environment(c)
		case "method":
			a.before(c)
		case "option":
			a.check(c, false, "name", "value")
			key, v := c.attrs["name"], c.attrs["value"]
			if !a.once("option." + key) {
				continue
			}
			if !c.nonempty("name") || !c.present("value") {
				a.invalid("option."+key, "Specify the option name and value.")
			}
			switch key {
			case "MAIN_CLASS_NAME":
				app.MainClass = v
			case "VM_PARAMETERS":
				app.VMArgs = a.args(key, v)
			case "PROGRAM_PARAMETERS":
				app.ProgramArgs = a.args(key, v)
			case "WORKING_DIRECTORY":
				dir := a.expand(key, v)
				if !c.nonempty("value") {
					a.invalid(key, "Provide a working directory or omit this option.")
				}
				if !filepath.IsAbs(dir) {
					dir = filepath.Join(a.ProjectRoot, dir)
				}
				app.WorkingDir = filepath.Clean(dir)
			case "PASS_PARENT_ENVS":
				app.InheritEnv = a.boolean(key, v)
			case "ALTERNATIVE_JRE_PATH":
				jre = v
			case "ALTERNATIVE_JRE_PATH_ENABLED":
				useJRE = a.boolean(key, v)
			default:
				a.unsupported(key)
			}
		default:
			a.unsupported(c.name)
		}
	}
	if macro.MatchString(app.MainClass) {
		a.block(model.Unsupported, "E_UNKNOWN_MACRO", "MAIN_CLASS_NAME", "Specify the literal JVM main class without macros.")
	} else if !mainClass.MatchString(app.MainClass) {
		a.invalid("MAIN_CLASS_NAME", "Set an explicit, fully qualified JVM main class.")
	}
	if useJRE {
		app.JDK = model.JDK{Source: "configuration", Home: a.expand("ALTERNATIVE_JRE_PATH", jre)}
		if strings.TrimSpace(jre) == "" {
			a.invalid("ALTERNATIVE_JRE_PATH", "Specify the enabled JDK home.")
		}
	} else if jre != "" && !a.seen["option.ALTERNATIVE_JRE_PATH_ENABLED"] {
		a.invalid("ALTERNATIVE_JRE_PATH_ENABLED", "Specify whether the alternative JDK is enabled.")
	}
	for _, entry := range [][2]string{
		{"option.WORKING_DIRECTORY", "workingDir"}, {"option.PASS_PARENT_ENVS", "inheritEnv"},
		{"method", "buildBeforeLaunch"}, {"option.VM_PARAMETERS", "vmArgs"},
		{"option.PROGRAM_PARAMETERS", "programArgs"}, {"envs", "env"},
	} {
		if !a.seen[entry[0]] {
			app.Defaulted = append(app.Defaulted, entry[1])
		}
	}
}

func (a *adapter) environment(n *node) {
	a.check(n, true)
	for _, c := range n.children {
		if c.name != "env" {
			a.unsupported("envs/" + c.name)
			continue
		}
		a.check(c, false, "name", "value")
		name := c.attrs["name"]
		if !c.nonempty("name") || strings.Contains(name, "=") || !c.present("value") {
			a.invalid("envs", "Provide a nonempty variable name without '=' and a value.")
			continue
		}
		key := name
		if runtime.GOOS == "windows" {
			key = strings.ToUpper(key)
		}
		if !a.once("env." + key) {
			continue
		}
		a.Application.Env[name] = a.expand("envs", c.attrs["value"])
	}
}

func (a *adapter) before(n *node) {
	a.check(n, true, "v")
	if n.attrs["v"] != "2" {
		a.block(model.Unsupported, "E_UNSUPPORTED_BEFORE_STEP", "method@v", "Use an explicit version 2 before-launch list. Legacy methods can inherit IDE template tasks.")
	}
	a.Application.Build = false
	for _, c := range n.children {
		if c.name != "option" {
			a.unsupported("method/" + c.name)
			continue
		}
		if c.attrs["name"] == "Make" && !a.once("method.Make") {
			continue
		}
		if c.attrs["enabled"] == "false" {
			continue
		}
		if c.attrs["name"] != "Make" || c.attrs["enabled"] != "true" {
			a.block(model.Unsupported, "E_UNSUPPORTED_BEFORE_STEP", "method", "Only an enabled Make step is supported. Disable other before-launch tasks explicitly.")
			continue
		}
		a.check(c, false, "name", "enabled")
		a.Application.Build = true
	}
}
