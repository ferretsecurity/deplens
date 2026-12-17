package analyze

import (
	"fmt"
	"path"
	"regexp"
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
	case "ash", "bash":
		return groupedShellAcceptsScript(node.Next.Next, shell == "bash")
	case "sh", "dash", "ksh":
	default:
		return false
	}
	for arg := node.Next.Next; arg != nil; arg = arg.Next {
		flags, ok := strings.CutPrefix(arg.Value, "-")
		if arg.Value == "-o" || arg.Value == "+o" {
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

// Bash and ash read options even after -c. Each grouped -o consumes a
// separate option name. Docker must still supply the first operand.
func groupedShellAcceptsScript(arg *parser.Node, bash bool) bool {
	if bash && arg != nil && arg.Value == "--login" {
		arg = arg.Next
	}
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
				case "posix", "functrace", "braceexpand", "histexpand", "interactive-comments", "keyword", "onecmd", "physical", "privileged", "hashall", "history", "ignoreeof", "emacs":
					if !bash {
						return false
					}
				default:
					return false
				}
			case 'a', 'b', 'e', 'f', 'l', 'm', 'u', 'v', 'x', 'C', 'E':
			case 'h', 'i', 'k', 'p', 't', 'B', 'H', 'P', 'T':
				if !bash {
					return false
				}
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
		// A later malformed expansion need not hide an earlier complete install.
		// Only recover a plain command chain without quoting or substitutions.
		if len(cmd.Files) == 0 {
			if prefix := dockerInstallPrefix.FindString(script); prefix != "" {
				packages, _ = commandSystemPackages.shellPackages(strings.TrimSpace(strings.TrimSuffix(prefix, "&&")), "RUN")
			}
		}
		return packages.dependencies, []string{fmt.Sprintf("Dockerfile RUN shell could not be parsed: %v", err)}
	}
	return packages.dependencies, packages.warnings
}

var dockerInstallPrefix = regexp.MustCompile(`^[ \t]*(?:apt(?:-get)?[ \t]+update[ \t]*&&[ \t]*)?(?:apt(?:-get)?[ \t]+install|apk[ \t]+add)[ \t]+[A-Za-z0-9._+@=:\t -]+&&`)

// An ERB directive looks like shell redirection. For one optional word,
// parse both possible commands and keep only dependencies common to both.
var dockerERBWord = regexp.MustCompile(`<%-?[ \t]+(?:if|unless)[ \t]+[A-Za-z_]\w*\??[ \t]+-?%>[ \t]*([a-z0-9][a-z0-9.+-]*)[ \t]*<%-?[ \t]+end[ \t]+-?%>`)

func dockerERBRunDependencies(cmd *instructions.RunCommand, pins map[string]bool) ([]DependencyReference, []string) {
	if !cmd.PrependShell || len(cmd.Files) > 0 || len(cmd.CmdLine) != 1 {
		return nil, nil
	}
	script := cmd.CmdLine[0]
	m := dockerERBWord.FindStringSubmatchIndex(script)
	if m == nil || strings.Count(script, "<%") != 2 {
		return nil, nil
	}
	before, after := script[:m[0]], script[m[1]:]
	if before == "" || !strings.ContainsAny(before[len(before)-1:], " \t") || (after != "" && !strings.ContainsAny(after[:1], " \t")) {
		return nil, nil
	}
	scan := func(word string) ([]DependencyReference, []string) {
		variant := *cmd
		variant.CmdLine = []string{before + word + after}
		return dockerRunDependencies(&variant, pins)
	}
	present, warnings := scan(script[m[2]:m[3]])
	absent, other := scan("")
	type key struct{ kind, raw, name string }
	common := make(map[key]bool, len(absent))
	for _, d := range absent {
		common[key{string(d.PackageType), d.Raw, d.Name}] = true
	}
	kept := present[:0]
	for _, d := range present {
		if common[key{string(d.PackageType), d.Raw, d.Name}] {
			kept = append(kept, d)
		}
	}
	return kept, append(warnings, other...)
}
