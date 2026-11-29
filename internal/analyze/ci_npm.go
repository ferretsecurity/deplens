package analyze

import (
	"fmt"
	"path"
	"regexp"
	"strings"

	"mvdan.cc/sh/v3/syntax"
)

// CI scripts produce references and warnings separately so literal packages
// survive alongside commands whose arguments cannot be resolved offline.
func ciNPMPackages(value any, group string) ([]DependencyReference, []string) {
	var deps []DependencyReference
	var messages []string
	switch script := value.(type) {
	case []any:
		for i, entry := range script {
			refs, warnings := ciNPMPackages(entry, fmt.Sprintf("%s[%d]", group, i))
			deps = append(deps, refs...)
			messages = append(messages, warnings...)
		}
	case string:
		if !ciNPMCommand.MatchString(script) {
			return nil, nil
		}
		tree, err := syntax.NewParser().Parse(strings.NewReader(script), "")
		if err != nil {
			return nil, []string{fmt.Sprintf("%s: npm command shell could not be parsed: %v", group, err)}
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
				words := make([]shellWord, len(node.Args))
				for i, word := range node.Args {
					words[i].value, words[i].literal = shellLiteralParts(word.Parts, false)
				}
				if len(words) > 0 && !functions[words[0].value] {
					refs, warnings := ciNPMCommandPackages(words, group)
					deps = append(deps, refs...)
					messages = append(messages, warnings...)
				}
				return false
			}
			return true
		})
	}
	return deps, messages
}

var ciNPMCommand = regexp.MustCompile(`\b(npm|npx|corepack)\b`)

var ciNPMOptions = dockerOptions{
	flags:  strings.Fields(`-g --global -D --save-dev -S --save -E --save-exact --no-save --save-prod --save-optional --no-audit --no-fund --silent -s --quiet -q --verbose --legacy-peer-deps --force -f --ignore-scripts --activate -y --yes --no-install`),
	valued: strings.Fields(`--registry --prefix --cache --userconfig --workspace -w --loglevel --tag --omit --include`),
}

func ciNPMCommandPackages(words []shellWord, group string) ([]DependencyReference, []string) {
	if len(words) == 0 || !words[0].literal {
		return nil, nil
	}
	// Support the common sudo wrapper without interpreting arbitrary sudo options.
	if words[0].value == "sudo" {
		words = words[1:]
	}
	if len(words) == 0 || !words[0].literal {
		return nil, nil
	}
	executable := words[0].value
	if strings.Contains(executable, "/") && !strings.HasPrefix(executable, "/") {
		return nil, nil
	}
	executable = path.Base(executable)
	if executable != "npm" && executable != "npx" && executable != "corepack" {
		return nil, nil
	}
	if executable == "npm" && len(words) == 2 && (words[1].value == "--version" || words[1].value == "-v" || words[1].value == "--help") {
		return nil, nil
	}
	var deps []DependencyReference
	warning := func(reason string) ([]DependencyReference, []string) { return deps, []string{group + ": " + reason} }
	ready := executable == "npx"
	options := true
	for i := 1; i < len(words); i++ {
		word := words[i]
		if !word.literal {
			return warning("unresolved npm command argument")
		}
		value := word.value
		if options && value == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(value, "-") {
			// npx --package installs explicit packages; remaining argv is the command.
			if executable == "npx" && (value == "-p" || value == "--package" || strings.HasPrefix(value, "--package=")) {
				spec, attached := strings.CutPrefix(value, "--package=")
				if !attached {
					i++
					if i >= len(words) || !words[i].literal {
						return warning("unresolved npx package argument")
					}
					spec = words[i].value
				}
				dep, ok := ciNPMPackage(spec, group)
				if !ok {
					return warning("unsupported npm package specifier: " + spec)
				}
				deps = append(deps, dep)
				continue
			}
			n := ciNPMOptions.consumed(value)
			if n == 0 || i+n > len(words) {
				return warning("unsupported npm command option: " + value)
			}
			i += n - 1
			continue
		}
		if !ready {
			if executable == "npm" && value != "install" && value != "i" && value != "add" {
				return nil, nil
			}
			if executable == "corepack" && value != "prepare" && value != "use" && value != "install" {
				return nil, nil
			}
			ready = true
			continue
		}
		if executable == "npx" && len(deps) > 0 {
			return deps, nil
		}
		dep, ok := ciNPMPackage(value, group)
		if !ok {
			return warning("unsupported npm package specifier: " + value)
		}
		if executable == "corepack" && dep.Name != "pnpm" && dep.Name != "yarn" && dep.Name != "npm" {
			return warning("unsupported Corepack package manager: " + value)
		}
		deps = append(deps, dep)
		if executable == "npx" {
			return deps, nil
		}
	}
	return deps, nil
}

func ciNPMPackage(raw, group string) (DependencyReference, bool) {
	if raw == "" {
		return DependencyReference{}, false
	}
	name, spec := raw, ""
	if at := strings.Index(raw[1:], "@"); at >= 0 {
		name, spec = raw[:at+1], raw[at+2:]
	}
	if !npmOverrideName.MatchString(name) || strings.ContainsAny(raw, "$`\\") {
		return DependencyReference{}, false
	}
	if spec == "" {
		spec = "*"
	}
	dep := packageJSONDependency(name, spec, group, ScopeBuild)
	dep.PackageType = "npm"
	dep.Raw = raw
	if dep.OriginKind != OriginRegistry || !npmOverrideName.MatchString(dep.Name) || !npmOverrideRegistrySpec(dep.VersionConstraint) {
		return DependencyReference{}, false
	}
	return dep, true
}
