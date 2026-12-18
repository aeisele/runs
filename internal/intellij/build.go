package intellij

import (
	"path/filepath"
	"strings"

	"github.com/aeisele/runs/internal/model"
)

// Gradle and Maven serialize nested option objects. Inspect every layer,
// including attributes on list entries, so new settings fail closed.
func (a *adapter) options(n *node, visit func(string, *node)) {
	a.check(n, true)
	for _, c := range n.children {
		if c.name != "option" || !c.nonempty("name") {
			a.unsupported(n.name + "/" + c.name)
			continue
		}
		key := c.attrs["name"]
		if a.once(n.name + "." + key) {
			visit(key, c)
		}
	}
}

func (a *adapter) scalar(n *node) string {
	a.check(n, false, "name", "value")
	return n.attrs["value"]
}

func (a *adapter) object(n *node, kind string) *node {
	a.check(n, true, "name")
	if len(n.children) != 1 || n.children[0].name != kind {
		a.invalid(n.attrs["name"], "Expected one "+kind+" element.")
		return nil
	}
	return n.children[0]
}

func (a *adapter) list(n *node, kind string) model.Arguments {
	obj := a.object(n, kind)
	if obj == nil {
		return nil
	}
	a.check(obj, true)
	var result model.Arguments
	for _, item := range obj.children {
		a.check(item, false, "value")
		if item.name != "option" || !item.present("value") {
			a.invalid(n.attrs["name"], "Specify an option value for every list item.")
			continue
		}
		result = append(result, a.expand(n.attrs["name"], item.attrs["value"]))
	}
	return result
}

func (a *adapter) entries(n *node, visit func(string, string)) {
	obj := a.object(n, "map")
	if obj == nil {
		return
	}
	a.check(obj, true)
	for _, entry := range obj.children {
		a.check(entry, false, "key", "value")
		if entry.name != "entry" || !entry.nonempty("key") || !entry.present("value") {
			a.invalid(n.attrs["name"], "Specify key and value on each map entry.")
			continue
		}
		visit(entry.attrs["key"], entry.attrs["value"])
	}
}

func (a *adapter) projectDir(n *node) string {
	field := n.attrs["name"]
	dir := a.expand(field, a.scalar(n))
	if strings.TrimSpace(dir) == "" {
		return ""
	}
	if !filepath.IsAbs(dir) {
		dir = filepath.Join(a.ProjectRoot, dir)
	}
	return filepath.Clean(dir)
}

func (a *adapter) buildConfig(n *node, tool, factory, settings string) {
	a.Kind = tool
	b := &model.BuildInvocation{Tool: tool, InheritEnv: true, Env: model.Environment{}, Options: model.Arguments{}}
	a.Build = b
	a.header(n, factory)
	for _, c := range n.children {
		if !a.once(c.name) {
			continue
		}
		switch c.name {
		case settings:
			if tool == "gradle" {
				a.options(c, a.gradleOption)
			} else {
				a.options(c, a.mavenSetting)
			}
		case "envs":
			a.environment(c, b.Env)
		case "method":
			a.check(c, true, "v")
			if c.attrs["v"] != "2" {
				a.unsupported("method@v")
			}
			for i, op := range c.children {
				if op.name != "option" || op.attrs["enabled"] != "false" {
					a.skip("E_UNSUPPORTED_BEFORE_STEP", beforeStep(i, op), "Build-tool configurations cannot run before-launch steps. They are skipped when ignored.")
				}
			}
		case "ExternalSystemDebugServerProcess", "ExternalSystemReattachDebugProcess", "ExternalSystemDebugDisabled",
			"DebugAllEnabled", "GradleProfilingDisabled", "GradleCoverageDisabled", "RunAsTest":
			// These flags control other IDE runners. A test-mode request
			// changes the execution semantics even during a normal run.
			if tool != "gradle" || len(c.attrs) != 0 || len(c.children) != 0 || (c.text != "true" && c.text != "false") || (c.name == "RunAsTest" && c.text != "false") {
				a.unsupported(c.name)
			}
		default:
			a.unsupported(c.name)
		}
	}
	// IntelliJ can serialize the entire Gradle command in scriptParameters
	// with an empty task list. Only split off an explicit leading task.
	if tool == "gradle" && len(b.Tasks) == 0 && len(b.Options) > 0 && !strings.HasPrefix(b.Options[0], "-") {
		b.Tasks, b.Options = b.Options[:1:1], b.Options[1:]
	}
	items, field, dirField := b.Tasks, "taskNames", "externalProjectPath"
	if tool == "maven" {
		items, field, dirField = b.Goals, "goals", "workingDirPath"
	}
	if b.WorkingDir == "" {
		a.invalid(dirField, "Specify the build working directory, for example $PROJECT_DIR$.")
	}
	if !explicitTarget(items, tool) {
		a.invalid(field, "Specify a task or goal explicitly. Put build options in their options field.")
	}
	if a.Status == model.Deferred {
		a.Status = model.Supported
	}
}

// Do not mistake values of leading switches for a task or a goal. Once
// there is a target, pass the rest of the original array to the build tool.
func explicitTarget(args []string, tool string) bool {
	for i := 0; i < len(args); i++ {
		s := args[i]
		if strings.TrimSpace(s) == "" {
			return false
		}
		if !strings.HasPrefix(s, "-") {
			return true
		}
		if strings.HasPrefix(s, "-D") && len(s) > 2 || strings.HasPrefix(s, "-P") && len(s) > 2 {
			continue
		}
		switch s {
		case "-q", "--quiet", "--offline", "--debug":
			continue
		case "-pl", "--projects", "-f", "--file", "-P", "--activate-profiles":
			if tool != "maven" {
				return false
			}
			i++
		case "-B", "-o", "-U", "-X", "-e", "-am", "-amd", "--batch-mode", "--also-make":
			if tool != "maven" {
				return false
			}
		case "-i", "--info", "--no-daemon", "--stacktrace", "--parallel":
			if tool != "gradle" {
				return false
			}
		default:
			return false
		}
	}
	return false
}

func (a *adapter) gradleOption(key string, c *node) {
	b := a.Build
	switch key {
	case "externalProjectPath":
		b.WorkingDir = a.projectDir(c)
	case "externalSystemIdString":
		if a.scalar(c) != "GRADLE" {
			a.invalid(key, "Specify GRADLE as the external system.")
		}
	case "executionName":
		a.scalar(c)
	case "taskDescriptions":
		a.list(c, "list")
	case "taskNames":
		b.Tasks = a.list(c, "list")
	case "scriptParameters":
		b.Options = a.args(key, a.scalar(c))
	case "env":
		a.entries(c, func(k, v string) { a.putEnv(b.Env, k, v) })
	case "passParentEnvs":
		b.InheritEnv = a.boolean(key, a.scalar(c))
	case "vmOptions":
		if a.scalar(c) != "" {
			a.unsupported(key)
		}
	default:
		a.unsupported(key)
	}
}

func (a *adapter) mavenSetting(key string, c *node) {
	switch key {
	case "myGeneralSettings":
		if a.scalar(c) != "" {
			a.unsupported(key)
		}
	case "myRunnerSettings":
		if len(c.children) == 0 {
			if a.scalar(c) != "" {
				a.unsupported(key)
			}
		} else if obj := a.object(c, "MavenRunnerSettings"); obj != nil {
			a.options(obj, a.mavenRunner)
		}
	case "myRunnerParameters":
		if obj := a.object(c, "MavenRunnerParameters"); obj != nil {
			a.options(obj, a.mavenParameter)
		}
	default:
		a.unsupported(key)
	}
}

func (a *adapter) mavenRunner(key string, c *node) {
	b := a.Build
	switch key {
	case "environmentProperties":
		a.entries(c, func(k, v string) { a.putEnv(b.Env, k, v) })
	case "passParentEnv":
		b.InheritEnv = a.boolean(key, a.scalar(c))
	case "mavenProperties":
		a.entries(c, func(k, v string) {
			if !propertyName.MatchString(k) {
				a.invalid(key, "Use a Maven property name without whitespace or '='.")
				return
			}
			if a.once("property." + k) {
				b.Options = append(b.Options, "-D"+k+"="+a.expand(key, v))
			}
		})
	case "skipTests":
		if a.boolean(key, a.scalar(c)) && a.once("property.skipTests") {
			b.Options = append(b.Options, "-DskipTests=true")
		}
	case "runMavenInBackground", "delegateBuildToMaven":
		a.boolean(key, a.scalar(c)) // IDE scheduling and delegation preferences.
	case "vmOptions", "jreName":
		if a.scalar(c) != "" {
			a.unsupported(key)
		}
	default:
		a.unsupported(key)
	}
}

func (a *adapter) profile(name string, enabled bool) {
	if strings.ContainsAny(name, ", \t\r\n") || strings.HasPrefix(name, "!") || strings.HasPrefix(name, "-") || strings.HasPrefix(name, "+") || name == "" {
		a.invalid("profiles", "Specify each profile ID separately without activation prefixes.")
		return
	}
	if !a.once("profile." + name) {
		return
	}
	if !enabled {
		name = "!" + name
	}
	a.Build.Profiles = append(a.Build.Profiles, name)
}

func (a *adapter) mavenParameter(key string, c *node) {
	b := a.Build
	switch key {
	case "workingDirPath":
		b.WorkingDir = a.projectDir(c)
	case "goals":
		b.Goals = a.list(c, "list")
	case "cmdOptions":
		b.Options = append(b.Options, a.args(key, a.scalar(c))...)
	case "profiles":
		for _, id := range a.list(c, "set") {
			a.profile(id, true)
		}
	case "profilesMap":
		a.entries(c, func(id, value string) { a.profile(a.expand(key, id), a.boolean(key, value)) })
	case "pomFileName":
		if name := a.scalar(c); name != "" {
			b.Options = append(b.Options, "-f", a.expand(key, name))
		}
	case "projectsCmdOptionValues":
		for _, project := range a.list(c, "list") {
			if project == "" {
				a.invalid(key, "Specify the Maven project selector.")
			}
			b.Options = append(b.Options, "-pl", project)
		}
	case "resolveToWorkspace":
		if a.boolean(key, a.scalar(c)) {
			a.unsupported(key)
		}
	case "multimoduleDir":
		if a.scalar(c) != "" {
			a.unsupported(key)
		}
	default:
		a.unsupported(key)
	}
}
