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
	apkArch         bool
	bareVariable    bool
	quotedVariable  bool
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

// The shell parser includes a following && or || chain in a function's
// body. Keep those commands visible even when the function is never used.
// Only inspect a helper's block when the next statement calls it directly.
func dockerFunctionBlocks(tree *syntax.File) map[*syntax.FuncDecl]*syntax.Block {
	var blocks map[*syntax.FuncDecl]*syntax.Block
	for i, stmt := range tree.Stmts {
		fn, ok := stmt.Cmd.(*syntax.FuncDecl)
		if !ok || stmt.Background || stmt.Negated {
			continue
		}
		body := fn.Body
		for {
			chain, ok := body.Cmd.(*syntax.BinaryCmd)
			if !ok || (chain.Op != syntax.AndStmt && chain.Op != syntax.OrStmt) {
				break
			}
			body = chain.X
		}
		block, ok := body.Cmd.(*syntax.Block)
		if !ok {
			continue
		}
		if blocks == nil {
			blocks = make(map[*syntax.FuncDecl]*syntax.Block)
		}
		if body != fn.Body {
			blocks[fn] = block
			continue
		}
		if i+1 < len(tree.Stmts) {
			next := tree.Stmts[i+1]
			if chain, ok := next.Cmd.(*syntax.BinaryCmd); ok && (chain.Op == syntax.AndStmt || chain.Op == syntax.OrStmt) {
				next = chain.X
			}
			if call, ok := next.Cmd.(*syntax.CallExpr); ok && len(call.Args) > 0 && call.Args[0].Lit() == fn.Name.Value {
				blocks[fn] = nil
			}
		}
	}
	return blocks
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
	var blocks map[*syntax.FuncDecl]*syntax.Block
	if commands&commandSystemPackages != 0 {
		blocks = dockerFunctionBlocks(tree)
	}
	var skip *syntax.Block
	functions := make(map[string]bool)
	syntax.Walk(tree, func(node syntax.Node) bool {
		switch node := node.(type) {
		case *syntax.FuncDecl:
			functions[node.Name.Value] = true
			block, ok := blocks[node]
			skip = block
			return ok
		case *syntax.Block:
			if node == skip {
				skip = nil
				return false
			}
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
					arg.quotedVariable = len(raw) > 2 && raw[0] == '"' && raw[len(raw)-1] == '"' &&
						bareShellVariable.MatchString(raw[1:len(raw)-1])
					arg.packagePattern = systemPackagePattern.MatchString(raw) || localArchiveGlob.MatchString(raw) ||
						debArchitecturePattern.MatchString(raw) || conditionalVersionOperand.MatchString(raw)
					arg.apkArch = apkArchOption.MatchString(raw)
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
