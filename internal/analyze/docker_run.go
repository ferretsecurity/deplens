package analyze

import (
	"fmt"
	"path"
	"strings"

	"github.com/moby/buildkit/frontend/dockerfile/instructions"
	"github.com/moby/buildkit/frontend/dockerfile/parser"
)

// Docker appends the RUN text as one argument to the configured SHELL.
func dockerShellAcceptsScript(node *parser.Node) bool {
	if !node.Attributes["json"] || node.Next == nil {
		return false
	}
	shell := path.Base(node.Next.Value)
	switch shell {
	case "ash":
		return ashAcceptsScript(node.Next.Next)
	case "sh", "bash", "dash", "ksh":
	default:
		return false
	}
	for arg := node.Next.Next; arg != nil; arg = arg.Next {
		// Bash also accepts a final -o in a short option group, e.g. -euo pipefail.
		flags, ok := strings.CutPrefix(arg.Value, "-")
		opts, withOption := strings.CutSuffix(flags, "o")
		combined := shell == "bash" && ok && withOption && strings.Trim(opts, "abefhiklmptuvxBCEHPT") == ""
		if arg.Value == "-o" || arg.Value == "+o" || combined {
			arg = arg.Next
			if arg == nil {
				return false
			}
			continue
		}
		if !ok || flags == "" || strings.Trim(flags, "abefhiklmnptuvxcBCEHPT") != "" || strings.Contains(flags, "n") {
			return false
		}
		if strings.Contains(flags, "c") {
			return arg.Next == nil
		}
	}
	return false
}

// ash consumes options even after -c. Each o in a short option group
// consumes the next argument, so the script must still be the first operand.
func ashAcceptsScript(arg *parser.Node) bool {
	command := false
	for ; arg != nil; arg = arg.Next {
		flags, ok := strings.CutPrefix(arg.Value, "-")
		if arg.Value == "+o" {
			flags, ok = "o", true
		}
		if !ok || flags == "" {
			return false
		}
		for _, flag := range flags {
			switch flag {
			case 'c':
				command = true
			case 'o':
				arg = arg.Next
				if arg == nil {
					return false
				}
				switch arg.Value {
				case "pipefail", "errexit", "nounset", "xtrace", "noglob", "noclobber", "verbose",
					"allexport", "notify", "monitor", "errtrace", "vi":
				default:
					return false
				}
			case 'a', 'b', 'e', 'f', 'l', 'm', 'u', 'v', 'x', 'C', 'E':
			default:
				return false
			}
		}
	}
	return command
}

func dockerRunDependencies(cmd *instructions.RunCommand, pins map[string]bool) ([]DependencyReference, []string) {
	const commands = commandPip | commandSystemPackages | commandNPM
	if !cmd.PrependShell {
		packages := commands.argvPackages(cmd.CmdLine, "RUN")
		return packages.dependencies, packages.warnings
	}
	script := strings.Join(cmd.CmdLine, " ")
	if len(cmd.Files) == 1 && parser.MustParseHeredoc(script) != nil {
		file := cmd.Files[0]
		script = file.Data
		if file.Chomp {
			script = parser.ChompHeredocContent(script)
		}
		// A shebang can select an arbitrary interpreter.
		if strings.HasPrefix(script, "#!") {
			return nil, nil
		}
	} else if len(cmd.Files) > 0 {
		// Empty heredocs preserve the command's redirections without parsing data.
		var command strings.Builder
		command.WriteString(script)
		for _, file := range cmd.Files {
			command.WriteByte('\n')
			command.WriteString(file.Name)
		}
		script = command.String()
	}
	if len(cmd.Files) > 0 {
		pins = nil
	}
	packages, err := commands.shellPackagesWithPins(script, "RUN", pins)
	if err != nil {
		return nil, []string{fmt.Sprintf("Dockerfile RUN shell could not be parsed: %v", err)}
	}
	return packages.dependencies, packages.warnings
}
