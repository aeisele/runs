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

// Accept self-contained options. Never let a launcher option, classpath
// override or @file consume the planned -cp or replace the main class.
func supportedVM(arg string) bool {
	switch arg {
	case "-ea", "-da", "-esa", "-dsa", "-enableassertions", "-disableassertions", "-enablesystemassertions", "-disablesystemassertions", "-verbose", "-server", "-client", "--enable-preview":
		return true
	}
	key, _, _ := strings.Cut(arg, "=")
	if key == "-Djava.class.path" || strings.HasPrefix(key, "-Djdk.module.") || strings.HasPrefix(key, "-Xbootclasspath") {
		return false
	}
	for _, prefix := range []string{"-D", "-X", "-ea:", "-da:", "-verbose:", "-javaagent:", "-agentlib:", "-agentpath:"} {
		if strings.HasPrefix(arg, prefix) && len(arg) > len(prefix) {
			return true
		}
	}
	return false
}
