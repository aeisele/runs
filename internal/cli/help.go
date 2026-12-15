package cli

import "fmt"

const help = `runs • IntelliJ run configurations

  runs                         Choose a configuration in a terminal
  runs list                    See numbers, names and full IDs
  runs show 0                  Inspect the first entry
  runs plan "My App"           Check a launch without running it
  runs run 0 --trust           Run the first entry
  runs debug 0 --trust         Wait for a debugger on 127.0.0.1:5005
  runs doctor                  Check project and tool availability
  runs completion bash|zsh     Print a shell completion script

Use --root <directory> to choose the project. Quote names containing spaces.
Add --workspace to include private .idea/workspace.xml configurations.
Use ↑↓ to select, ←→ to change action, / to filter and Enter to confirm.
Numbers start at 0 and may change. Prefer full IDs in scripts.
--trust allows repository code to run for one invocation.
--ignore-unsupported launches ignorable entries without their unsupported settings.

Use runs <command> --help for examples or runs --version for the version.
`

var commands = []string{"list", "show", "plan", "run", "debug", "doctor", "completion", "help"}

var usage = map[string]string{
	"list":       "runs list [--root <directory>] [--json]",
	"show":       "runs show <selector> [--root <directory>] [--json]",
	"plan":       "runs plan <selector> [--root <directory>] [--module :path] [--java-home <directory>] [--ignore-unsupported] [--debug [--port N] [--no-suspend]] [--json]",
	"debug":      "runs debug <selector> --trust [--port N] [--no-suspend] [--root <directory>] [--module :path] [--java-home <directory>] [--ignore-unsupported] [-- args...]",
	"run":        "runs run <selector> --trust [--root <directory>] [--module :path] [--java-home <directory>] [--ignore-unsupported] [-- args...]",
	"doctor":     "runs doctor [--root <directory>] [--json]",
	"completion": "runs completion bash|zsh",
	"help":       "runs help [command]",
}

var examples = map[string]string{
	"list":       "List shared configurations without running project code.\n\n  runs list --root ./server\n  runs list --json",
	"show":       "Inspect settings and diagnostics without running project code.\n\n  runs show 0\n  runs show \"My App\" --json\n  runs show 'intellij:.run/Example.run.xml#0'",
	"plan":       "Check static blockers and show deferred steps. No build is started.\n\n  runs plan 0 --json\n  runs plan \"My App\" --module :server",
	"run":        "Launch a configuration. Review the project before granting --trust for this invocation.\n\n  runs run 0 --trust\n  runs run \"My App\" --trust -- \"extra argument\"",
	"debug":      "Launch a JVM with JDWP on 127.0.0.1. Wait for attachment by default.\nUse --no-suspend to start immediately. Only debug on a trusted host.\n\n  runs debug 0 --trust\n  jdb -connect com.sun.jdi.SocketAttach:hostname=127.0.0.1,port=5005\n  runs debug 0 --trust --port 6006 --no-suspend",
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
	case "show", "plan", "run", "debug":
		text += "\nChoose a number, exact name or full ID from runs list. Quote names with spaces.\nNumbers start at 0 and may change. Use a full ID for numeric or duplicate names.\n"
	}
	if command == "show" || command == "run" || command == "debug" {
		text += "Omit the selector at a terminal to choose from a menu.\n"
	}
	if command == "plan" || command == "run" || command == "debug" {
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
	return "Choose a configuration from runs list. Try " + example(command, "0") + "."
}

func example(command, selector string) string {
	line := "runs " + command + " " + selector
	if command == "run" || command == "debug" {
		line += " --trust"
	}
	return line
}
