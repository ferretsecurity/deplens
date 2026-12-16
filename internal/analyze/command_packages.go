package analyze

import (
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

type shellWord struct {
	value           string
	literal         bool
	debPin          string
	packagePattern  bool
	optionalAptFlag bool
	bareVariable    bool
}

type commandSet uint8

const (
	commandNPM commandSet = 1 << iota
	commandPip
	commandSystemPackages
	commandGo
)

type commandPackages struct {
	dependencies []DependencyReference
	warnings     []string
}

func (packages *commandPackages) addCommand(commands commandSet, words []shellWord, group string) {
	if commands&commandNPM != 0 {
		dependencies, warnings := npmCommandPackages(words, group)
		packages.dependencies = append(packages.dependencies, dependencies...)
		packages.warnings = append(packages.warnings, warnings...)
	}
	if commands&commandGo != 0 {
		packages.dependencies = append(packages.dependencies, goInstallPackages(words, group)...)
	}
	if commands&(commandPip|commandSystemPackages) != 0 {
		packages.dependencies = append(packages.dependencies, installCommandDependencies(words, group, commands)...)
	}
}

func (commands commandSet) argvPackages(argv []string, group string) commandPackages {
	words := make([]shellWord, len(argv))
	for i, word := range argv {
		words[i] = shellWord{value: word, literal: true}
	}
	var packages commandPackages
	packages.addCommand(commands, words, group)
	return packages
}

func (commands commandSet) shellPackages(script, group string) (commandPackages, error) {
	return commands.shellPackagesWithPins(script, group, nil)
}

func (commands commandSet) shellPackagesWithPins(script, group string, pins map[string]bool) (commandPackages, error) {
	tree, err := syntax.NewParser().Parse(strings.NewReader(script), "")
	if err != nil {
		return commandPackages{}, err
	}
	var packages commandPackages
	flagStart, flagName := -1, ""
	if commands&commandSystemPackages != 0 {
		flagStart, flagName = aptFlagBinding(script)
	}
	functions := make(map[string]bool)
	syntax.Walk(tree, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.FuncDecl:
			functions[node.Name.Value] = true
			return false
		case *syntax.CmdSubst, *syntax.ProcSubst, *syntax.Redirect:
			return false
		case *syntax.CallExpr:
			words := make([]shellWord, 0, len(node.Args))
			aptInstall := len(node.Args) >= 3 && (node.Args[0].Lit() == "apt" || node.Args[0].Lit() == "apt-get") &&
				node.Args[1].Lit() == "install"
			bound := aptInstall && int(node.Pos().Offset()) == flagStart
			// Do not carry Docker ENV facts across arbitrary shell statements.
			pinned := aptInstall && len(pins) > 0 && dockerAptPrefix.MatchString(script[:node.Args[0].Pos().Offset()])
			for _, word := range node.Args {
				var arg shellWord
				arg.value, arg.literal = shellLiteralParts(word.Parts, false)
				if !arg.literal && commands&commandSystemPackages != 0 {
					raw := script[word.Pos().Offset():word.End().Offset()]
					// A standalone, unquoted comment substitution produces no argument.
					// Drop it before option parsing so it cannot consume a value slot.
					if len(word.Parts) == 1 && strings.HasPrefix(raw, "`#") {
						if sub, ok := word.Parts[0].(*syntax.CmdSubst); ok && sub.Backquotes && len(sub.Stmts) == 0 {
							continue
						}
					}
					arg.optionalAptFlag = bound && (raw == "$"+flagName || raw == "${"+flagName+"}")
					arg.debPin = debUnresolvedPin(raw)
					arg.bareVariable = bareShellVariable.MatchString(raw)
					arg.packagePattern = systemPackagePattern.MatchString(raw)
					if pinned && strings.HasPrefix(raw, "${") && strings.HasSuffix(raw, "}") && pins[raw[2:len(raw)-1]] {
						arg.packagePattern = true
					}
				}
				words = append(words, arg)
			}
			if len(words) > 0 && !functions[words[0].value] {
				packages.addCommand(commands, words, group)
			}
			return false
		}
		return true
	})
	return packages, nil
}

func shellLiteralParts(parts []syntax.WordPart, quoted bool) (string, bool) {
	var value strings.Builder
	for _, part := range parts {
		switch part := part.(type) {
		case *syntax.Lit:
			for i := 0; i < len(part.Value); i++ {
				ch := part.Value[i]
				if ch == '\\' && i+1 < len(part.Value) {
					next := part.Value[i+1]
					if !quoted || strings.ContainsRune("$`\"\\\n", rune(next)) {
						i++
						if next != '\n' {
							value.WriteByte(next)
						}
						continue
					}
				}
				if !quoted && (strings.ContainsRune("*?[{}", rune(ch)) || ch == '~' && i == 0 && value.Len() == 0) {
					return "", false
				}
				value.WriteByte(ch)
			}
		case *syntax.SglQuoted:
			if part.Dollar {
				return "", false
			}
			value.WriteString(part.Value)
		case *syntax.DblQuoted:
			if part.Dollar {
				return "", false
			}
			text, ok := shellLiteralParts(part.Parts, true)
			if !ok {
				return "", false
			}
			value.WriteString(text)
		default:
			return "", false
		}
	}
	return value.String(), true
}
