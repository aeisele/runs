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
	for i := 0; i < len(words); i++ {
		switch word := words[i]; word {
		case "--", "--help", "-h", "--version":
			return
		case "--root", "--module", "--java-home":
			i++
			if i == len(words) {
				return
			}
			if word == "--root" {
				root = words[i]
			}
		case "--trust", "--json":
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
			flags = append(flags, "--root", "--version")
		case "list", "doctor", "show":
			flags = append(flags, "--root", "--json")
		case "run", "plan":
			flags = append(flags, "--root")
			if command == "run" {
				flags = append(flags, "--trust")
			} else {
				flags = append(flags, "--json")
			}
			if !buildTarget(root, target) {
				flags = append(flags, "--java-home", "--module")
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
	case "show", "plan", "run":
		dir, err := discovery.Root(".", root)
		if err != nil {
			return
		}
		report, _ := scan(dir)
		counts := make(map[string]int)
		for _, s := range report.Configurations {
			counts[s.Name]++
			counts[s.ID]++
		}
		for _, s := range report.Configurations {
			suggest(strconv.Itoa(s.Index))
			if counts[s.Name] == 1 && !discovery.Numeric(s.Name) && !strings.HasPrefix(s.Name, "-") {
				suggest(s.Name)
			}
			suggest(s.ID)
		}
	}
}

func buildTarget(root, target string) bool {
	if target == "" {
		return false
	}
	dir, err := discovery.Root(".", root)
	if err != nil {
		return false
	}
	_, specs := scan(dir)
	spec, d := discovery.Lookup(specs, target)
	return d == nil && spec.Build != nil
}
