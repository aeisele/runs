package cli

import (
	"errors"
	"path/filepath"
	"slices"
	"strings"

	"runs/internal/planner"
)

const help = `runs launches shared IntelliJ Application, Spring Boot, Gradle and Maven configurations.

Usage
  runs list [--json]
  runs show <name-or-id> [--json]
  runs plan <name-or-id> [--json] [--module :path] [--java-home directory]
  runs run <name-or-id> --trust [--module :path] [--java-home directory] [-- args...]
  runs doctor [--json]
  runs --help | --version

Use --root <directory> to override the nearest project root.
Only Application and Spring Boot accept --java-home, --module and trailing arguments.
--trust permits arbitrary repository and build code for this run only.
`

type options struct {
	command, target, root string
	json, trust           bool
	overrides             planner.Overrides
}

func parse(args []string) (options, error) {
	var o options
	if i := slices.Index(args, "--"); i >= 0 {
		o.overrides.Extra = args[i+1:]
		args = args[:i]
	}
	o.json = slices.Contains(args, "--json")
	var positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--json":
		case "--trust":
			o.trust = true
		case "--root", "--module", "--java-home":
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
				return o, errors.New("An option is missing its value.")
			}
			switch arg {
			case "--root":
				o.root = args[i]
			case "--module":
				o.overrides.Module = args[i]
				if args[i] != ":" && (!strings.HasPrefix(args[i], ":") || strings.Contains(args[i], "::") || strings.HasSuffix(args[i], ":")) {
					return o, errors.New("Use an absolute Gradle project path such as : or :app for --module.")
				}
			case "--java-home":
				path, err := filepath.Abs(args[i])
				if err != nil {
					return o, errors.New("Invalid --java-home path.")
				}
				o.overrides.JavaHome = path
			}
		case "--help", "-h", "--version":
			positional = append(positional, arg)
		default:
			if strings.HasPrefix(arg, "-") {
				return o, errors.New("Unknown option.")
			}
			positional = append(positional, arg)
		}
	}
	if len(positional) == 0 {
		return o, errors.New("Specify a command.")
	}
	o.command = positional[0]
	count := 1
	switch o.command {
	case "list", "doctor", "--help", "-h", "--version":
	case "run", "plan", "show":
		count = 2
	default:
		return o, errors.New("Unknown command.")
	}
	if len(positional) != count {
		return o, errors.New("Incorrect number of arguments.")
	}
	if count == 2 {
		o.target = positional[1]
	}
	if o.command == "run" && o.json {
		return o, errors.New("run does not support --json.")
	}
	if o.command != "run" && o.overrides.Extra != nil {
		return o, errors.New("Only run accepts arguments after --.")
	}
	if o.command != "run" && o.command != "plan" && (o.overrides.Module != "" || o.overrides.JavaHome != "") {
		return o, errors.New("Only plan and run accept --module or --java-home.")
	}
	return o, nil
}
