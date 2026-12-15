// Package model holds the normalized configuration shared by the adapter and planner.
package model

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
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
	VMArgs      Arguments   `json:"vmArgs"`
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

var sensitiveKey = regexp.MustCompile(`(?i)(password|passwd|passphrase|secret|token|(api|access|private)[._-]?key|authorization|credentials?|spring\.application\.json)(\[\d+\])?$`)
var embeddedSecret = regexp.MustCompile(`(?i)(://[^\s/@]+@|[?&;](password|passwd|secret|token|access_token|api[._-]?key)=)`)

// Inspection retains the argument boundaries. Only the original array is
// passed to Java. Arbitrary positional secrets cannot be identified reliably.
func (a Arguments) Redacted() []string {
	out := slices.Clone([]string(a))
	for i := 0; i < len(out); i++ {
		key, value, assigned := strings.Cut(out[i], "=")
		if embeddedSecret.MatchString(key) {
			out[i] = "<redacted>"
			continue
		}
		if assigned && embeddedSecret.MatchString(value) {
			out[i] = key + "=<redacted>"
			continue
		}
		if !sensitiveKey.MatchString(key) {
			continue
		}
		if assigned {
			out[i] = key + "=<redacted>"
		} else if strings.HasPrefix(key, "-") && i+1 < len(out) {
			i++
			out[i] = "<redacted>"
		}
	}
	return out
}

func (a Arguments) MarshalJSON() ([]byte, error) {
	return json.Marshal(a.Redacted())
}
