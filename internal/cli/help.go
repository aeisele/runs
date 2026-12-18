package cli

import "fmt"

const help = `runs • IntelliJ run configurations

  runs                         Choose a configuration in a terminal
  runs list                    See numbers, names and full IDs
  runs show 0                  Inspect the first entry and what running it starts
  runs run 0                   Run the first entry
  runs debug 0                 Run it with a debugger port on 127.0.0.1:5005
  runs doctor                  Check project and tool availability
  runs completion bash|zsh     Print a shell completion script

run and debug list the commands they will start and ask before starting them.
Add --batch to start without asking, for scripts and agents. --quiet then
also hides the list.

Use --root <directory> to choose the project. Quote names containing spaces.
Add --workspace to include private .idea/workspace.xml configurations.
Use ↑↓ to select, ←→ to change action, / to filter and Enter to confirm.
In the picker, w toggles --workspace and i toggles --ignore-unsupported.
Numbers start at 0 and may change. Prefer full IDs in scripts.
--ignore-unsupported launches ignorable entries without their unsupported settings.

Use runs <command> --help for examples or runs --version for the version.
`

var commands = []string{"list", "show", "run", "debug", "doctor", "completion", "help"}

var usage = map[string]string{
	"list":       "runs list [--root <directory>] [--json]",
	"show":       "runs show <selector> [--root <directory>] [--json]",
	"debug":      "runs debug <selector> [--port N] [--no-suspend] [--batch [--quiet]] [--root <directory>] [--module :path] [--java-home <directory>] [--ignore-unsupported] [-- args...]",
	"run":        "runs run <selector> [--batch [--quiet]] [--root <directory>] [--module :path] [--java-home <directory>] [--ignore-unsupported] [-- args...]",
	"doctor":     "runs doctor [--root <directory>] [--json]",
	"completion": "runs completion bash|zsh",
	"help":       "runs help [command]",
}

var examples = map[string]string{
	"list":       "List shared configurations without running project code.\n\n  runs list --root ./server\n  runs list --json",
	"show":       "Inspect settings, diagnostics and the commands run would start, without\nrunning project code.\n\n  runs show 0\n  runs show \"My App\" --json\n  runs show 'intellij:.run/Example.run.xml#0'",
	"run":        "List the commands a configuration starts, ask, then run them. The build and\nthe application run with your permissions.\n\n  runs run 0\n  runs run \"My App\" -- \"extra argument\"\n  runs run 0 --batch --quiet",
	"debug":      "Launch a JVM with JDWP on 127.0.0.1. Wait for attachment by default.\nUse --no-suspend to start immediately. Only debug on a trusted host.\n\n  runs debug 0\n  jdb -connect com.sun.jdi.SocketAttach:hostname=127.0.0.1,port=5005\n  runs debug 0 --port 6006 --no-suspend",
	"doctor":     "Check the root, configuration status, wrappers and installed tools without executing them.\n\n  runs doctor --root ./server --json",
	"completion": "Load completion in the current shell. In Zsh, initialize compinit first.\n\n  eval \"$(runs completion bash)\"\n  source <(runs completion zsh)",
}

func commandHelp(command string) string {
	if command == "" || command == "help" {
		return help
	}
	text := examples[command] + "\n\nUsage\n  " + usage[command] + "\n"
	if command != "completion" {
		text += "\nAdd --workspace to include private .idea/workspace.xml configurations.\n"
	}
	switch command {
	case "show", "run", "debug":
		text += "\nChoose a number, exact name or full ID from runs list. Quote names with spaces.\nNumbers start at 0 and may change. Use a full ID for numeric or duplicate names.\nOmit the selector at a terminal to choose from a menu.\n"
	}
	if command == "run" || command == "debug" {
		text += "\nAt a terminal, Enter or y starts the listed commands. Any other key cancels.\n--batch starts without asking and works without a terminal. --quiet hides the list.\n"
		text += "Application, Spring Boot and JUnit accept --module and --java-home.\nOnly Application and Spring Boot accept extra arguments.\n"
		text += "--ignore-unsupported drops unsupported settings that runs list marks ignorable.\n"
	}
	return text
}

func usageHint(command string) string {
	if cmd := usage[command]; cmd != "" {
		return fmt.Sprintf("Usage: %s\nSee runs %s --help for examples.", cmd, command)
	}
	return "Try runs list or runs --help."
}

func missingSelector(command string) string {
	return "Choose a configuration from runs list. Try runs " + command + " 0."
}

func example(command, selector string) string {
	return "runs " + command + " " + selector
}
