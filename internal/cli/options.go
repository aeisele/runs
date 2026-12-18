package cli

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/aeisele/runs/internal/planner"
)

type options struct {
	command, target, root string
	json, help, workspace bool
	// batch launches without confirmation. quiet hides its summary.
	batch, quiet bool
	overrides    planner.Overrides
}

func parse(args []string) (options, error) {
	var o options
	if i := slices.Index(args, "--"); i >= 0 {
		o.overrides.Extra = args[i+1:]
		args = args[:i]
	}
	o.json = slices.Contains(args, "--json")
	var noSuspend bool
	port := 0
	var argsAfterCommand []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch arg {
		case "--json":
		case "--help", "-h":
			o.help = true
		case "--batch":
			o.batch = true
		case "--quiet":
			o.quiet = true
		case "--trust":
			return o, errors.New("--trust is no longer needed. At a terminal, run and debug ask before starting anything. Add --batch to start without asking.")
		case "--workspace":
			o.workspace = true
		case "--ignore-unsupported":
			o.overrides.IgnoreUnsupported = true
		case "--no-suspend":
			noSuspend = true
		case "--port":
			i++
			if i >= len(args) || port != 0 || strings.Trim(args[i], "0123456789") != "" {
				return o, errors.New("Specify one --port between 1 and 65535.")
			}
			port, _ = strconv.Atoi(args[i])
			if port < 1 || port > 65535 {
				return o, errors.New("Specify one --port between 1 and 65535.")
			}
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
				if arg == "plan" {
					return o, errors.New("runs plan was replaced by runs show, which also shows what run starts.")
				}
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
	case "show", "run", "debug":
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
	if o.command == "debug" {
		o.overrides.Debug = planner.NewDebug(port, noSuspend)
	} else if port != 0 || noSuspend {
		return o, errors.New("--port and --no-suspend require runs debug.")
	}
	launch := o.command == "run" || o.command == "debug"
	if launch && o.json {
		return o, errors.New("Run and debug do not support --json. Use runs show 0 --json for inspection.")
	}
	if !launch && o.overrides.Extra != nil {
		return o, errors.New("Only run and debug accept arguments after --.")
	}
	if !launch && (o.overrides.Module != "" || o.overrides.JavaHome != "") {
		return o, errors.New("Only run and debug accept --module or --java-home.")
	}
	if !launch && o.command != "" && o.overrides.IgnoreUnsupported {
		return o, errors.New("Only run and debug accept --ignore-unsupported.")
	}
	return o, nil
}
