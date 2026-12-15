package intellij

import (
	"errors"
	"regexp"
	"strings"
	"unicode"
)

// Double quotes can group part of a token. Only a backslash immediately
// before a double quote is an escape. No shell is involved.
func tokenize(s string) ([]string, error) {
	args := []string{}
	var buf strings.Builder
	quoted, started := false, false
	for i, c := range s {
		switch {
		case c == '\\' && i+1 < len(s) && s[i+1] == '"':
			continue
		case c == '"' && (i == 0 || s[i-1] != '\\'):
			quoted = !quoted
		case !quoted && unicode.IsSpace(c):
			if started {
				args = append(args, buf.String())
				buf.Reset()
				started = false
			}
			continue
		default:
			buf.WriteRune(c)
		}
		started = true
	}
	if quoted {
		return nil, errors.New("unmatched double quote")
	}
	if started {
		args = append(args, buf.String())
	}
	return args, nil
}

var macro = regexp.MustCompile(`\$[^$\r\n]+\$`)

func expand(value, root, home string) (string, bool) {
	ok := !strings.Contains(value, "${")
	result := macro.ReplaceAllStringFunc(value, func(token string) string {
		switch token {
		case "$PROJECT_DIR$":
			return root
		case "$USER_HOME$":
			if home != "" {
				return home
			}
		}
		ok = false
		return token
	})
	return result, ok
}

// Options whose value follows as a separate token. Each keeps the planned
// classpath launch intact. Other separate-value options select a jar, module,
// module path or source file, and therefore conflict with -cp and the main class.
var vmValueOptions = map[string]bool{
	"--add-opens": true, "--add-exports": true, "--add-reads": true,
	"--add-modules": true, "--enable-native-access": true, "--limit-modules": true,
}

// launchConflict reports a JVM option that replaces the planned classpath,
// main class or launch mode, or a bare word that java would take as the main
// class. Every other option passes through to java unchanged.
func launchConflict(arg string) bool {
	key, _, _ := strings.Cut(arg, "=")
	switch key {
	case "-cp", "-classpath", "--class-path", "-p", "--module-path", "--upgrade-module-path",
		"--patch-module", "-m", "--module", "-jar", "--source", "-d", "--describe-module",
		"--list-modules", "--validate-modules", "--dry-run", "-version", "--version",
		"-showversion", "--show-version", "-help", "-h", "-?", "--help", "-X", "--help-extra",
		"-Djava.class.path":
		return true
	}
	return !strings.HasPrefix(arg, "-") || strings.HasPrefix(key, "-Djdk.module.") ||
		strings.HasPrefix(arg, "-Xbootclasspath") || strings.HasPrefix(arg, "-splash:")
}

// vmConflict checks a complete VM_PARAMETERS array. A trailing option
// without its value would consume the planned -cp.
func vmConflict(args []string) bool {
	for i := 0; i < len(args); i++ {
		if vmValueOptions[args[i]] {
			i++
			if i == len(args) || strings.HasPrefix(args[i], "-") {
				return true
			}
		} else if launchConflict(args[i]) {
			return true
		}
	}
	return false
}
