package intellij

import (
	"strings"

	"github.com/aeisele/runs/internal/model"
)

func (a *adapter) junitOption(n *node) bool {
	key, v := n.attrs["name"], n.attrs["value"]
	switch key {
	case "TEST_SEARCH_SCOPE":
		// Never translate a project-wide search into a single module.
		a.check(n, true, "name")
		if len(n.children) != 1 || n.children[0].name != "value" || n.children[0].attrs["defaultName"] != "singleModule" {
			a.unsupported(key)
		} else {
			a.check(n.children[0], false, "defaultName")
		}
		return true
	case "TEST_OBJECT":
		a.JUnit.Selector = v
	case "MAIN_CLASS_NAME":
		a.JUnit.Class = v
	case "METHOD_NAME":
		a.JUnit.Method = v
	case "PACKAGE_NAME":
		// IntelliJ may retain the class's package in class/method mode.
		a.testPackage = v
	default:
		return false
	}
	a.check(n, false, "name", "value")
	if !n.present("value") {
		a.invalid(key, "Specify a literal JUnit selector value.")
	}
	return true
}

func (a *adapter) checkJUnit() {
	j := a.JUnit
	j.Module = a.Application.Module
	if len(a.Application.ProgramArgs) != 0 {
		a.unsupported("PROGRAM_PARAMETERS")
	}
	switch j.Selector {
	case "class":
		if j.Method != "" {
			a.invalid("METHOD_NAME", "Remove the method name for a JUnit class selection.")
		}
	case "method":
		if !mainClass.MatchString(j.Method) || strings.Contains(j.Method, ".") || macro.MatchString(j.Method) {
			a.invalid("METHOD_NAME", "Specify a single JUnit method name without parameters or wildcards.")
		}
	default:
		a.block(model.Unsupported, "E_UNSUPPORTED_JUNIT_SELECTOR", "TEST_OBJECT", "Choose an explicit JUnit class or method. Other test selections cannot be reproduced safely.")
		return
	}
	if !mainClass.MatchString(j.Class) || macro.MatchString(j.Class) {
		a.invalid("MAIN_CLASS_NAME", "Specify the literal JVM name of one JUnit test class.")
	}
	if a.testPackage != "" && (!strings.Contains(j.Class, ".") || j.Class[:strings.LastIndex(j.Class, ".")] != a.testPackage) {
		a.invalid("PACKAGE_NAME", "Use the package of the selected JUnit class or omit this option.")
	}
}
