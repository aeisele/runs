// Package model holds the normalized configuration shared by the adapter and planner.
package model

import (
	"encoding/json"
	"regexp"
	"slices"
	"strings"
)

const (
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
}

func Error(code, message, hint string) Diagnostic {
	return Diagnostic{Code: code, Severity: "error", Message: message, Hint: hint}
}

type Summary struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Kind        string       `json:"kind"`
	Format      string       `json:"format"`
	Type        string       `json:"type"`
	Source      string       `json:"source"`
	Status      string       `json:"status"`
	Diagnostics []Diagnostic `json:"diagnostics"`
}

type RunSpec struct {
	Summary
	ProjectRoot string       `json:"projectRoot"`
	Application *Application `json:"application,omitempty"`
}

type JDK struct {
	Source   string `json:"source"`
	Home     string `json:"home,omitempty"`
	Deferred bool   `json:"deferred"`
}

type Application struct {
	MainClass   string      `json:"mainClass"`
	Module      string      `json:"module,omitempty"`
	VMArgs      Arguments   `json:"vmArgs"`
	ProgramArgs Arguments   `json:"programArgs"`
	Env         Environment `json:"env"`
	InheritEnv  bool        `json:"inheritEnv"`
	WorkingDir  string      `json:"workingDir"`
	Build       bool        `json:"buildBeforeLaunch"`
	JDK         JDK         `json:"jdk"`
	Defaulted   []string    `json:"defaulted"`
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

var sensitiveKey = regexp.MustCompile(`(?i)(password|passwd|secret|token|api[._-]?key|authorization|credential[s]?)$`)

// Inspection retains the argument boundaries. Only the original array is
// passed to Java. Arbitrary positional secrets cannot be identified reliably.
func (a Arguments) Redacted() []string {
	out := slices.Clone([]string(a))
	for i := 0; i < len(out); i++ {
		key, _, assigned := strings.Cut(out[i], "=")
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
