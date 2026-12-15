package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"runs/internal/planner"
)

type options struct {
	command, target, root string
	json, trust, help     bool
	overrides             planner.Overrides
}

func parse(args []string) (options, error) {
	var o options
	if i := slices.Index(args, "--"); i >= 0 {
		o.overrides.Extra = args[i+1:]
		args = args[:i]
	}
	o.json = slices.Contains(args, "--json")
	var argsAfterCommand []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--json":
		case "--help", "-h":
			o.help = true
		case "--trust":
			o.trust = true
		case "--root", "--module", "--java-home":
			i++
			if i >= len(args) || args[i] == "" || strings.HasPrefix(args[i], "--") {
				return o, fmt.Errorf("%s requires a value", arg)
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
		default:
			if strings.HasPrefix(arg, "-") && arg != "--version" {
				return o, errors.New("Unknown option. Check the flags for this command.")
			}
			if o.command == "" {
				if arg != "--version" && !slices.Contains(commands, arg) {
					return o, errors.New("Unknown command.")
				}
				o.command = arg
			} else {
				argsAfterCommand = append(argsAfterCommand, arg)
			}
		}
	}
	if o.command == "help" {
		if len(argsAfterCommand) > 1 || len(argsAfterCommand) == 1 && !slices.Contains(commands, argsAfterCommand[0]) {
			return o, errors.New("Choose one command to get help.")
		}
		o.help = true
		if len(argsAfterCommand) == 1 {
			o.command = argsAfterCommand[0]
		}
	}
	if o.help {
		return o, nil
	}
	switch o.command {
	case "show", "plan", "run":
		if len(argsAfterCommand) > 1 {
			return o, fmt.Errorf("Choose one configuration. Quote names with spaces, for example %s.", example(o.command, `"My App"`))
		}
		if len(argsAfterCommand) == 1 {
			o.target = argsAfterCommand[0]
			if o.target == "" {
				return o, errors.New(missingSelector(o.command))
			}
		}
	case "completion":
		if len(argsAfterCommand) != 1 || (argsAfterCommand[0] != "bash" && argsAfterCommand[0] != "zsh") || o.json {
			return o, errors.New("Choose a shell with runs completion bash or runs completion zsh.")
		}
		o.target = argsAfterCommand[0]
	default:
		if len(argsAfterCommand) > 0 {
			return o, errors.New("This command takes no configuration. Try runs show 0 to inspect one.")
		}
	}
	if o.command == "run" && o.json {
		return o, errors.New("run does not support --json. Use runs plan 0 --json for inspection.")
	}
	if o.command != "run" && o.overrides.Extra != nil {
		return o, errors.New("Only run accepts arguments after --.")
	}
	if o.command != "run" && o.command != "plan" && (o.overrides.Module != "" || o.overrides.JavaHome != "") {
		return o, errors.New("Only plan and run accept --module or --java-home.")
	}
	return o, nil
}
