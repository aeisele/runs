package cli

import (
	_ "embed"
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"runs/internal/discovery"
)

//go:embed completion.bash
var bashCompletion string

//go:embed completion.zsh
var zshCompletion string

var completionScripts = map[string]string{"bash": bashCompletion, "zsh": zshCompletion}

// The last word is the prefix at the cursor. Only consider earlier words
// for command context. Never parse candidate data as shell source.
func complete(out io.Writer, words []string) {
	if len(words) == 0 {
		return
	}
	prefix := words[len(words)-1]
	words = words[:len(words)-1]
	suggest := func(values ...string) {
		for _, v := range values {
			if v != "" && strings.HasPrefix(v, prefix) && display(v) == v {
				fmt.Fprintln(out, v)
			}
		}
	}
	var command, root, target string
	workspace := false
	for i := 0; i < len(words); i++ {
		switch word := words[i]; word {
		case "--", "--help", "-h", "--version":
			return
		case "--root", "--module", "--java-home", "--port":
			i++
			if i == len(words) {
				return
			}
			if word == "--root" {
				root = words[i]
			}
		case "--workspace":
			workspace = true
		case "--trust", "--json", "--debug", "--no-suspend", "--ignore-unsupported":
		default:
			if command == "" {
				command = word
			} else {
				target = word
			}
		}
	}
	if strings.HasPrefix(prefix, "-") || target != "" || command == "list" || command == "doctor" {
		flags := []string{"--help"}
		switch command {
		case "":
			flags = append(flags, "--root", "--version", "--workspace", "--trust", "--ignore-unsupported")
		case "list", "doctor", "show":
			flags = append(flags, "--root", "--json", "--workspace")
		case "run", "plan", "debug":
			flags = append(flags, "--root", "--workspace")
			if command != "plan" {
				flags = append(flags, "--trust")
			} else {
				flags = append(flags, "--json")
			}
			flags = append(flags, "--ignore-unsupported")
			if !buildTarget(root, target, workspace) {
				flags = append(flags, "--java-home", "--module")
				if command == "plan" {
					flags = append(flags, "--debug")
				}
				if command == "debug" || slices.Contains(words, "--debug") {
					flags = append(flags, "--port", "--no-suspend")
				}
			}
		}
		for _, flag := range flags {
			if !slices.Contains(words, flag) {
				suggest(flag)
			}
		}
		return
	}
	switch command {
	case "", "help":
		suggest(commands...)
	case "completion":
		suggest("bash", "zsh")
	case "show", "plan", "run", "debug":
		dir, err := discovery.Root(".", root, workspace)
		if err != nil {
			return
		}
		report, _ := scan(dir, workspace)
		counts := make(map[string]int)
		for _, s := range report.Configurations {
			counts[s.Name]++
			counts[s.ID]++
		}
		for _, s := range report.Configurations {
			if command == "debug" && (s.Kind == "maven" || s.Kind == "gradle") {
				continue
			}
			suggest(strconv.Itoa(s.Index))
			if counts[s.Name] == 1 && !discovery.Numeric(s.Name) && !strings.HasPrefix(s.Name, "-") {
				suggest(s.Name)
			}
			suggest(s.ID)
		}
	}
}

func buildTarget(root, target string, workspace bool) bool {
	if target == "" {
		return false
	}
	dir, err := discovery.Root(".", root, workspace)
	if err != nil {
		return false
	}
	_, specs := scan(dir, workspace)
	spec, d := discovery.Lookup(specs, target)
	return d == nil && spec.Build != nil
}
