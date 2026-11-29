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
	switch path.Base(node.Next.Value) {
	case "sh", "bash", "ash", "dash", "ksh":
	default:
		return false
	}
	for arg := node.Next.Next; arg != nil; arg = arg.Next {
		if arg.Value == "-o" || arg.Value == "+o" {
			arg = arg.Next
			if arg == nil {
				return false
			}
			continue
		}
		flags, ok := strings.CutPrefix(arg.Value, "-")
		if !ok || flags == "" || strings.Trim(flags, "abefhiklmnptuvxcBCEHPT") != "" || strings.Contains(flags, "n") {
			return false
		}
		if strings.Contains(flags, "c") {
			return arg.Next == nil
		}
	}
	return false
}

func dockerRunDependencies(cmd *instructions.RunCommand) ([]DependencyReference, []string) {
	const installCommands = commandPip | commandSystemPackages
	if !cmd.PrependShell {
		words := make([]shellWord, len(cmd.CmdLine))
		for i, word := range cmd.CmdLine {
			words[i] = shellWord{word, true}
		}
		var packages commandPackages
		packages.addCommand(installCommands|commandNPM, words, "RUN")
		return append(packages.installs, packages.npm...), packages.warnings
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
	commands := installCommands
	if npmCommandPattern.MatchString(script) {
		commands |= commandNPM
	}
	packages, err := commands.shellPackages(script, "RUN")
	if err != nil {
		return nil, []string{fmt.Sprintf("Dockerfile RUN shell could not be parsed: %v", err)}
	}
	return append(packages.installs, packages.npm...), packages.warnings
}
