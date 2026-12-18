// Package intellij adapts IntelliJ run configuration XML.
package intellij

import (
	"fmt"
	"maps"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"

	"github.com/aeisele/runs/internal/discovery"
	"github.com/aeisele/runs/internal/model"
)

func Decode(root, home, path string, data []byte) ([]model.RunSpec, *model.Diagnostic) {
	workspace := path == discovery.Workspace
	configs, err := parse(data, workspace)
	if err != nil {
		d := model.Error("E_INVALID_XML", "Malformed or unsupported shared XML document.", "Use a ProjectRunConfigurationManager component with configuration elements.")
		if workspace {
			d = model.Error("E_INVALID_XML", "Malformed or unsupported private workspace.", "Check the project XML and its RunManager component.")
		}
		d.Source = path
		return nil, &d
	}
	var specs []model.RunSpec
	templates := map[string]bool{}
	if workspace {
		for _, n := range configs {
			if n.attrs["default"] == "true" {
				templates[n.attrs["type"]] = true
			}
		}
	}
	for i, n := range configs {
		if workspace && n.attrs["default"] == "true" {
			continue
		}
		a := adapter{home: home, seen: map[string]bool{}, reported: map[[3]string]bool{}}
		a.ProjectRoot = root
		a.Summary = model.Summary{
			ID: fmt.Sprintf("intellij:%s#%d", path, i), Name: n.attrs["name"],
			Kind: "unknown", Type: n.attrs["type"], Format: "intellij", Source: path,
			Status: model.Deferred, Diagnostics: []model.Diagnostic{},
		}
		if !n.nonempty("name") || !n.nonempty("type") {
			a.invalid("configuration", "Provide a display name and configuration type.")
		}
		if workspace {
			a.Workspace = "saved"
			if n.present("temporary") && a.boolean("temporary", n.attrs["temporary"]) {
				a.Workspace = "temporary"
			}
			delete(n.attrs, "temporary")
		}
		switch a.Type {
		case "Application":
			a.Kind = "application"
			a.application(n, "Application", "MAIN_CLASS_NAME")
		case "SpringBootApplicationConfigurationType":
			a.Kind = "spring_boot"
			a.application(n, "Spring Boot", "SPRING_BOOT_MAIN_CLASS")
		case "JUnit":
			a.Kind = "junit"
			a.JUnit = &model.JUnit{}
			a.application(n, "JUnit", "MAIN_CLASS_NAME")
		case "GradleRunConfiguration":
			a.buildConfig(n, "gradle", "Gradle", "ExternalSystemSettings")
		case "MavenRunConfiguration":
			a.buildConfig(n, "maven", "Maven", "MavenSettings")
		default:
			a.block(model.Unsupported, "E_UNSUPPORTED_TYPE", "type", fmt.Sprintf("IntelliJ type %q cannot run here. Choose an Application, Spring Boot, JUnit, Gradle or Maven configuration.", a.Type))
		}
		if templates[a.Type] && !a.seen["method"] {
			a.skip("E_UNSUPPORTED_TEMPLATE", "method", "The private configuration may inherit before-launch tasks from its template. Save an explicit version 2 task list in IntelliJ.")
		}
		specs = append(specs, a.RunSpec)
	}
	return specs, nil
}

type adapter struct {
	testPackage string
	model.RunSpec
	home     string
	seen     map[string]bool
	reported map[[3]string]bool
}

func (a *adapter) block(status, code, field, message string) {
	a.report(status, code, field, message, false)
}

// skip reports a setting that --ignore-unsupported may drop. The adapter
// must leave the rest of the specification complete without it.
func (a *adapter) skip(code, field, message string) {
	a.report(model.Unsupported, code, field, message, true)
}

func (a *adapter) report(status, code, field, message string, ignorable bool) {
	key := [3]string{code, field, message}
	if a.reported[key] {
		return
	}
	a.reported[key] = true
	d := model.Error(code, message, "")
	if ignorable {
		d.Hint = model.IgnoreHint
		d.Ignorable = true
	}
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
	a.skip("E_UNSUPPORTED_FIELD", field, "This setting is not supported.")
}

func (a *adapter) check(n *node, container bool, allowed ...string) {
	if n.text != "" {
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
	}
	if field == "VM_PARAMETERS" && vmConflict(args) {
		a.block(model.Unsupported, "E_UNSUPPORTED_FIELD", field, "Remove options that replace the classpath, main class or launch mode, such as -cp, -jar, -m, module paths, @files and bare words.")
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

func (a *adapter) header(n *node, factory string) {
	a.check(n, true, "name", "type", "factoryName", "default", "nameIsGenerated", "folderName")
	if n.present("factoryName") && n.attrs["factoryName"] != factory {
		a.unsupported("factoryName")
	}
	if n.present("default") && n.attrs["default"] != "false" {
		a.unsupported("default")
	}
}

func (a *adapter) application(n *node, factory, mainField string) {
	a.header(n, factory)
	app := &model.Application{
		VMArgs: []string{}, ProgramArgs: []string{}, Env: model.Environment{},
		Build: true, InheritEnv: true, WorkingDir: a.ProjectRoot,
		JDK: model.JDK{Source: "gradle_toolchain", Deferred: true}, Defaulted: []string{},
	}
	a.Application = app
	var spring springOptions
	if a.Kind == "spring_boot" {
		app.SpringBoot = &model.SpringBoot{IncludeProvided: true, Generated: []model.OptionSource{}}
	}
	var jre string
	var useJRE bool
	for _, c := range n.children {
		switch c.name {
		case "module", "envs", "method", "additionalParameters", "selectedOptions":
			if !a.once(c.name) {
				continue
			}
		}
		switch c.name {
		case "extension":
			a.extension(c)
		case "selectedOptions":
			// IntelliJ's editor can record which optional controls are visible.
			a.check(c, true)
			for _, option := range c.children {
				a.check(option, false, "name")
				if option.name != "option" || option.attrs["name"] != "environmentVariables" {
					a.unsupported(c.name)
				}
			}
		case "additionalParameters":
			if app.SpringBoot == nil {
				a.unsupported(c.name)
			} else {
				spring.properties = a.springProperties(c)
			}
		case "module":
			a.check(c, false, "name")
			app.Module = a.expand("module", c.attrs["name"])
			if !c.nonempty("name") {
				a.invalid("module", "Provide a module name or omit the module element.")
			}
		case "envs":
			a.environment(c, app.Env)
		case "method":
			a.before(c)
		case "option":
			key, v := c.attrs["name"], c.attrs["value"]
			if !a.once("option." + key) {
				continue
			}
			if a.JUnit != nil && a.junitOption(c) {
				continue
			}
			a.check(c, false, "name", "value")
			if app.SpringBoot != nil && a.springOption(c, &spring) {
				continue
			}
			if !c.nonempty("name") {
				a.invalid("option."+key, "Specify the option name and value.")
				continue
			}
			switch key {
			case mainField:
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
			case "USE_MODULE_PATH", "INCLUDE_PROVIDED_SCOPE":
				if a.boolean(key, v) {
					a.unsupported(key)
				}
			default:
				a.unsupported(key)
				continue
			}
			if !c.present("value") && key != "ALTERNATIVE_JRE_PATH" {
				a.invalid("option."+key, "Specify the option value.")
			}
		default:
			a.unsupported(c.name)
		}
	}
	if a.JUnit != nil {
		a.checkJUnit()
	} else if macro.MatchString(app.MainClass) {
		a.block(model.Unsupported, "E_UNKNOWN_MACRO", mainField, "Specify the literal JVM main class without macros.")
	} else if !mainClass.MatchString(app.MainClass) {
		a.invalid(mainField, "Set an explicit, fully qualified JVM main class.")
	}
	if app.SpringBoot != nil {
		a.springVM(spring)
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

// Coverage filters apply only to the IDE's coverage runner. Validate the
// shape narrowly so an unfamiliar extension still blocks a normal run.
func (a *adapter) extension(n *node) {
	if name := n.attrs["name"]; name != "coverage" {
		// Name the extension, so that two dropped ones stay apart.
		field := "extension"
		if plainName.MatchString(name) {
			field += "/" + name
		}
		a.unsupported(field)
		return
	}
	a.check(n, true, "name")
	for _, p := range n.children {
		a.check(p, true)
		if p.name != "pattern" {
			a.unsupported("extension/coverage")
			continue
		}
		for _, opt := range p.children {
			a.check(opt, false, "name", "value")
			key := opt.attrs["name"]
			if opt.name != "option" || !opt.present("value") || (key != "PATTERN" && key != "ENABLED") {
				a.unsupported("extension/coverage/pattern")
			}
		}
	}
}

func (a *adapter) environment(n *node, env model.Environment) {
	a.check(n, true)
	for _, c := range n.children {
		if c.name != "env" {
			a.unsupported("envs/" + c.name)
			continue
		}
		a.check(c, false, "name", "value")
		if !c.present("value") {
			a.invalid("envs", "Provide a nonempty variable name without '=' and a value.")
			continue
		}
		a.putEnv(env, c.attrs["name"], c.attrs["value"])
	}
}

func (a *adapter) putEnv(env model.Environment, name, value string) {
	if strings.TrimSpace(name) == "" || strings.Contains(name, "=") {
		a.invalid("envs", "Provide a nonempty variable name without '='.")
		return
	}
	key := name
	if runtime.GOOS == "windows" {
		key = strings.ToUpper(key)
	}
	if !a.once("env." + key) {
		return
	}
	env[name] = a.expand("envs", value)
}

// plainName matches IntelliJ identifiers such as RunConfigurationTask,
// Gradle.BeforeRunTask or an extension name. Only these are safe to show
// in a diagnostic field.
var plainName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_.-]{0,63}$`)

// beforeStep names the before-launch task at position i, so that each
// dropped task gets its own diagnostic: method#1/RunConfigurationTask.
// Only the task type is shown. Its attributes, such as a Gradle task
// list, can carry values and stay out of the output.
func beforeStep(i int, n *node) string {
	name := n.attrs["name"]
	if n.name != "option" {
		name = n.name
	}
	if !plainName.MatchString(name) {
		return fmt.Sprintf("method#%d", i)
	}
	return fmt.Sprintf("method#%d/%s", i, name)
}

func (a *adapter) before(n *node) {
	a.check(n, true, "v")
	if n.attrs["v"] != "2" {
		a.skip("E_UNSUPPORTED_BEFORE_STEP", "method@v", "Legacy before-launch lists can inherit IDE template tasks. Use an explicit version 2 list.")
	}
	a.Application.Build = false
	for i, c := range n.children {
		if c.name != "option" {
			a.skip("E_UNSUPPORTED_BEFORE_STEP", beforeStep(i, c), "Only an enabled Make step is supported. Other before-launch tasks are skipped when ignored.")
			continue
		}
		if c.attrs["name"] == "Make" && !a.once("method.Make") {
			continue
		}
		if c.attrs["enabled"] == "false" {
			continue
		}
		if c.attrs["name"] != "Make" || c.attrs["enabled"] != "true" {
			a.skip("E_UNSUPPORTED_BEFORE_STEP", beforeStep(i, c), "Only an enabled Make step is supported. Other before-launch tasks are skipped when ignored.")
			continue
		}
		a.check(c, false, "name", "enabled")
		a.Application.Build = true
	}
}
