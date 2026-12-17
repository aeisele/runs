// Package model holds the normalized configuration shared by the adapter and planner.
package model

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
	"unicode"
)

const (
	Supported   = "supported"
	Deferred    = "needs_resolution"
	Unsupported = "unsupported"
	Invalid     = "invalid"
)

type Diagnostic struct {
	Code       string   `json:"code"`
	Severity   string   `json:"severity"`
	Message    string   `json:"message"`
	Source     string   `json:"source,omitempty"`
	Field      string   `json:"field,omitempty"`
	Hint       string   `json:"hint,omitempty"`
	Candidates []string `json:"candidates,omitempty"`
	// Ignorable marks an unsupported setting that can be dropped while the
	// rest of the configuration still describes a complete launch.
	Ignorable bool `json:"ignorable,omitempty"`
}

func Error(code, message, hint string) Diagnostic {
	return Diagnostic{Code: code, Severity: "error", Message: message, Hint: hint}
}

const IgnoreHint = "Remove the setting, run it in IntelliJ, or pass --ignore-unsupported to launch without it."

// Ignorable reports whether errors exist and every one of them can be
// dropped with --ignore-unsupported.
func Ignorable(ds []Diagnostic) bool {
	found := false
	for _, d := range ds {
		if d.Severity == "error" {
			if !d.Ignorable {
				return false
			}
			found = true
		}
	}
	return found
}

type Summary struct {
	ID          string       `json:"id"`
	Index       int          `json:"index"`
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Format      string       `json:"format"`
	Type        string       `json:"type"`
	Source      string       `json:"source"`
	Workspace   string       `json:"workspace,omitempty"`
	JUnit       *JUnit       `json:"junit,omitempty"`
	Status      string       `json:"status"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

type JUnit struct {
	Selector string `json:"selector"`
	Class    string `json:"class"`
	Method   string `json:"method,omitempty"`
	Module   string `json:"module,omitempty"`
}

func (j JUnit) Target() string {
	if j.Selector == "method" {
		return j.Class + "#" + j.Method
	}
	return j.Class
}

type RunSpec struct {
	Summary
	ProjectRoot string           `json:"projectRoot"`
	Application *Application     `json:"application,omitempty"`
	Build       *BuildInvocation `json:"build,omitempty"`
}

type BuildInvocation struct {
	Tool       string      `json:"tool"`
	WorkingDir string      `json:"workingDir"`
	Tasks      Arguments   `json:"tasks,omitempty"`
	Goals      Arguments   `json:"goals,omitempty"`
	Profiles   []string    `json:"profiles,omitempty"`
	Options    Arguments   `json:"options"`
	Env        Environment `json:"env"`
	InheritEnv bool        `json:"inheritEnv"`
}

func (b BuildInvocation) Args() Arguments {
	if b.Tool == "gradle" {
		return append(slices.Clone(b.Tasks), b.Options...)
	}
	args := slices.Clone(b.Options)
	if len(b.Profiles) > 0 {
		args = append(args, "-P"+strings.Join(b.Profiles, ","))
	}
	return append(args, b.Goals...)
}

// A sensitive flag and its value can straddle two XML fields. Mask the
// assembled command before restoring the separate fields shown by show.
func (b BuildInvocation) MarshalJSON() ([]byte, error) {
	args := b.Args().Redacted()
	if b.Tool == "gradle" {
		b.Tasks = args[:len(b.Tasks)]
		b.Options = args[len(b.Tasks):]
	} else {
		b.Options = args[:len(b.Options)]
		b.Goals = args[len(args)-len(b.Goals):]
	}
	type view BuildInvocation
	return json.Marshal(view(b))
}

type JDK struct {
	Source   string `json:"source"`
	Home     string `json:"home,omitempty"`
	Deferred bool   `json:"deferred"`
}

type Application struct {
	MainClass   string      `json:"mainClass,omitempty"`
	Module      string      `json:"module,omitempty"`
	VMArgs      VMArguments `json:"vmArgs"`
	ProgramArgs Arguments   `json:"programArgs"`
	Env         Environment `json:"env"`
	InheritEnv  bool        `json:"inheritEnv"`
	WorkingDir  string      `json:"workingDir"`
	Build       bool        `json:"buildBeforeLaunch"`
	JDK         JDK         `json:"jdk"`
	Defaulted   []string    `json:"defaulted"`
	SpringBoot  *SpringBoot `json:"springBoot,omitempty"`
}

// Generated options refer to the final VM array by index. This keeps values
// behind the same redaction boundary as user-supplied VM arguments.
type SpringBoot struct {
	IncludeProvided bool           `json:"includeProvidedScope"`
	Generated       []OptionSource `json:"generatedVmOptions"`
}

type OptionSource struct {
	Index int    `json:"index"`
	Field string `json:"field"`
}

// Keep raw overrides available only to the executor. Both show and plan use
// this representation, including for invalid configurations.
type Environment map[string]string

func (e Environment) MarshalJSON() ([]byte, error) {
	redacted := make(map[string]string, len(e))
	for k := range e {
		redacted[k] = "<redacted>"
	}
	return json.Marshal(redacted)
}

type Arguments []string

// sensitiveWord matches names that usually hold a secret.
const sensitiveWord = `(password|passwd|passphrase|secret|token|(api|access|private|secret)[._-]?key|authorization|credentials?|signature)`

var sensitiveKey = regexp.MustCompile(`(?i)(` + sensitiveWord + `|spring\.application\.json)(\[\d+\])?$`)

// URL credentials and query parameters ending in a sensitive word, such as
// client_secret, refresh_token, access_key or X-Amz-Signature.
var embeddedSecret = regexp.MustCompile(`(?i)(://[^\s/@]+@|[?&;][\w.-]*` + sensitiveWord + `=)`)

// HTTP headers passed as one argument, as in -H "Authorization: Bearer x".
var headerSecret = regexp.MustCompile(`(?i)^\s*((?:proxy-)?authorization|cookie|[\w-]*` + sensitiveWord + `)\s*:\s*\S`)

// header masks the value of a sensitive header.
func header(s string) (string, bool) {
	m := headerSecret.FindStringSubmatchIndex(s)
	if m == nil {
		return s, false
	}
	return s[m[2]:m[3]] + ": <redacted>", true
}

// nested reports whether s holds a command line with a secret, as the
// values of --args=--password=x or -Dexec.args=--token x do.
func nested(s string) bool {
	words := strings.Fields(s)
	return len(words) > 0 && !slices.Equal(redact(words, false), words)
}

// Inspection retains the argument boundaries. Only the original array is
// passed to Java. Arbitrary positional secrets cannot be identified reliably.
// A sensitive flag masks the following argument, which is still inspected
// as a flag of its own. Program and build arguments are masked this way
// even when the value starts with '-', as in --password -s3cret.
func (a Arguments) Redacted() []string {
	return redact(a, false)
}

func (a Arguments) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Redacted())
}

// VMArguments are JVM options. No JVM option with a sensitive name takes
// the next argument as its value: a bare -Dname sets an empty property and
// -ea:example.Token names a class. A following option is therefore always
// shown, so the summary lists every option that runs. A following
// positional value is masked.
type VMArguments []string

func (a VMArguments) Redacted() []string {
	return redact(a, true)
}

func (a VMArguments) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Redacted())
}

// redact masks secrets in a copy of a. Sensitive names and URL credentials
// come first, so a masked value is never shown in part. Header and nested
// command-line forms apply only to arguments that are not otherwise masked.
func redact(a []string, jvm bool) []string {
	const mask = "<redacted>"
	out := slices.Clone(a)
	for i, arg := range a {
		// A value masked by the previous flag stays masked, but is still
		// inspected as a flag of its own.
		set := func(s string) {
			if out[i] != mask {
				out[i] = s
			}
		}
		key, value, assigned := strings.Cut(arg, "=")
		switch {
		case embeddedSecret.MatchString(key), strings.Contains(key, "://") && embeddedSecret.MatchString(arg):
			// A URL before the first '=' can hold a credential containing
			// '=', as in https://user:a=b@host. Mask all of it.
			out[i] = mask
		case sensitiveKey.MatchString(key):
			if assigned {
				set(key + "=" + mask)
			} else if strings.HasPrefix(key, "-") && i+1 < len(out) && !(jvm && strings.HasPrefix(a[i+1], "-")) {
				out[i+1] = mask
			}
		case assigned && embeddedSecret.MatchString(value):
			set(key + "=" + mask)
		default:
			if masked, ok := header(arg); ok {
				set(masked)
			} else if assigned && nested(value) {
				// The value is shorter than arg, so the recursion ends.
				set(key + "=" + mask)
			} else if !assigned && strings.ContainsFunc(arg, unicode.IsSpace) && nested(arg) {
				set(mask)
			} else if masked, ok := header(value); assigned && ok {
				set(key + "=" + masked)
			}
		}
	}
	return out
}
