package analyze

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

const toxEnvPart = `[A-Za-z0-9_][A-Za-z0-9_.-]*`
const toxEnvAlternatives = `\{` + toxEnvPart + `(?:,` + toxEnvPart + `)+\}`

var toxTestEnvSection = regexp.MustCompile(`^\[(testenv(?::(?:[A-Za-z0-9_]|` + toxEnvAlternatives +
	`)(?:[A-Za-z0-9_.-]|` + toxEnvAlternatives + `)*)?)\](?:[\t ]*[;#][^\]]*)?$`)
var toxPipFilePath = regexp.MustCompile(`^[A-Za-z0-9_./][A-Za-z0-9_./-]*$`)
var toxFactorPrefix = regexp.MustCompile(`^(!?[A-Za-z0-9_][A-Za-z0-9_.]*(?:[,-]!?[A-Za-z0-9_][A-Za-z0-9_.]*)*):[\t ]+`)
var toxPlainSection = regexp.MustCompile(`^\[([^\[\]#;]+)\](?:[\t ]*[;#][^\]]*)?$`)
var toxPlainOption = regexp.MustCompile(`^[A-Za-z0-9_.-]+$`)

const toxNonliteral = "{}$`\\%"

type toxParserConfig struct{}
type toxParser struct{}

func newToxParser(_ toxParserConfig) (sourceAnalyzer, error) {
	return toxParser{}, nil
}

type toxField struct {
	section string
	key     string
	lines   []toxValue
}

type toxValue struct {
	text string
	line int
}

func (toxParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	fields, err := toxFields(strings.TrimPrefix(string(content), "\ufeff"))
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse %s: %w", path, err)
	}
	if len(fields) == 0 {
		return sourceAnalyzerResult{}, nil
	}

	var dependencies []DependencyReference
	var incomplete []string
	for _, field := range fields {
		group := field.section + "." + field.key
		fieldStart := len(dependencies)
		for _, line := range field.lines {
			value, factor := line.text, ""
			if strings.HasPrefix(value, "[") || strings.HasSuffix(value, `\`) || strings.Count(value, "{") != strings.Count(value, "}") {
				incomplete = append(incomplete, fmt.Sprintf("%s at line %d has an unsupported multiline value", group, line.line))
				dependencies = dependencies[:fieldStart]
				break
			}
			if prefix := toxFactorPrefix.FindStringSubmatch(value); prefix != nil {
				factor, value = prefix[1], value[len(prefix[0]):]
			}

			var deps []DependencyReference
			complete := false
			if field.key == "deps" {
				if dep, ok := toxRequirement(value); ok {
					deps, complete = []DependencyReference{dep}, true
				}
			} else {
				args, valid := splitPyRequirementsOptionWords(value)
				if !valid {
					incomplete = append(incomplete, fmt.Sprintf("%s at line %d has an unclosed quote or escape", group, line.line))
					dependencies = dependencies[:fieldStart]
					break
				}
				deps, complete = toxPipInstall(value, args)
			}
			if !complete {
				incomplete = append(incomplete, fmt.Sprintf("%s at line %d has an unsupported value", group, line.line))
			}
			for _, dep := range deps {
				dep.PackageType = "pypi"
				dep.Scope = ScopeTest
				dep.Relationship = RelationshipDirect
				dep.SourceGroup = group
				if factor != "" {
					if dep.Attributes == nil {
						dep.Attributes = make(map[string]string)
					}
					dep.Attributes["tox_factor"] = factor
				}
				dependencies = append(dependencies, dep)
			}
		}
	}
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

// Check clear INI boundaries independently of which sections supply dependencies.
func validateToxINI(text string) error {
	sections := make(map[string]map[string]bool)
	var options map[string]bool
	section, optionIndent := "", -1
	for i, raw := range strings.Split(text, "\n") {
		value := strings.TrimSpace(raw)
		if value == "" || value[0] == '#' || value[0] == ';' {
			continue
		}
		indent := toxIndent(raw)
		if optionIndent >= 0 && indent > optionIndent {
			continue
		}
		optionIndent = -1
		delimiter := strings.IndexAny(value, "=:")
		if value[0] == '[' {
			if match := toxPlainSection.FindStringSubmatch(value); match != nil {
				section = match[1]
				options = sections[section]
				if options == nil {
					options = make(map[string]bool)
					sections[section] = options
				} else if section != "DEFAULT" {
					return fmt.Errorf("duplicate [%s] at line %d", section, i+1)
				}
				continue
			}
			if strings.LastIndexByte(value, ']') > 1 {
				// Resume duplicate option checks at the next unambiguous section.
				options = nil
				continue
			}
			if delimiter < 1 {
				return fmt.Errorf("malformed section header at line %d", i+1)
			}
		}
		if delimiter < 1 {
			continue
		}
		optionIndent = indent
		name := strings.TrimSpace(value[:delimiter])
		// Lowercasing arbitrary Unicode names can conflate distinct INI options.
		if options != nil && toxPlainOption.MatchString(name) {
			key := strings.ToLower(name)
			if options[key] {
				return fmt.Errorf("duplicate %s in [%s] at line %d", name, section, i+1)
			}
			options[key] = true
		}
	}
	return nil
}

func toxIndent(line string) int {
	indent := 0
	for _, char := range line {
		if !unicode.IsSpace(char) {
			break
		}
		indent++
	}
	return indent
}

// Tox INI values continue only on lines deeper than the preceding option.
// Track ignored option boundaries too, so examples in their values stay ignored.
func toxFields(text string) ([]toxField, error) {
	if err := validateToxINI(text); err != nil {
		return nil, err
	}
	var fields []toxField
	sections := make(map[string]bool)
	var keys map[string]bool
	var active *toxField
	section, keyIndent := "", -1
	for i, raw := range strings.Split(text, "\n") {
		value := stripPyRequirementsComment(raw)
		if value == "" || value[0] == '#' || value[0] == ';' {
			continue
		}
		indent := toxIndent(raw)
		if keyIndent >= 0 && indent > keyIndent {
			if active != nil {
				active.lines = append(active.lines, toxValue{text: value, line: i + 1})
			}
			continue
		}
		active, keyIndent = nil, -1
		if strings.HasPrefix(value, "[") {
			section = ""
			// Section selection still uses the original space and tab rule.
			if match := toxTestEnvSection.FindStringSubmatch(value); strings.TrimLeft(raw, " \t") == raw && match != nil {
				section = match[1]
				if sections[section] {
					return nil, fmt.Errorf("duplicate [%s] at line %d", section, i+1)
				}
				sections[section] = true
				keys = make(map[string]bool)
			}
			continue
		}
		delimiter := strings.IndexAny(value, "=:")
		if delimiter < 1 {
			if section != "" {
				return nil, fmt.Errorf("expected an option in [%s] at line %d", section, i+1)
			}
			continue
		}
		keyIndent = indent
		if section == "" {
			continue
		}

		name := strings.TrimSpace(value[:delimiter])
		key := strings.ToLower(name)
		switch key {
		case "deps", "commands", "commands_pre", "commands_post":
			if keys[key] {
				return nil, fmt.Errorf("duplicate %s in [%s] at line %d", name, section, i+1)
			}
			keys[key] = true
			if name != key {
				continue
			}
			fields = append(fields, toxField{section: section, key: name})
			active = &fields[len(fields)-1]
			if inline := strings.TrimSpace(value[delimiter+1:]); inline != "" {
				active.lines = append(active.lines, toxValue{text: inline, line: i + 1})
			}
		}
	}
	return fields, nil
}

func toxRequirement(value string) (DependencyReference, bool) {
	if strings.ContainsAny(value, toxNonliteral+"#") || isPythonArchive(value) {
		return DependencyReference{}, false
	}
	parsed := parsePEP508Dep(value)
	if parsed.originKind != "" || !validPyRequirementsDeclaration(parsed, value) {
		return DependencyReference{}, false
	}
	return DependencyReference{Raw: value, Name: parsed.name, VersionConstraint: parsed.versionConstraint,
		OriginKind: OriginRegistry, Attributes: parsed.attributes}, true
}

var toxPipFlags = commandOptions{flags: installOptions["pypi"].flags}
var toxPipFileOptions = commandOptions{valued: strings.Fields("-r --requirement -c --constraint")}

// Tox tokenizes argv and starts a program directly. Handle literal pip install
// only, and discard the whole invocation when a token could change its meaning.
func toxPipInstall(value string, args []string) ([]DependencyReference, bool) {
	if len(args) == 0 {
		return nil, true
	}
	executable := args[0]
	envPython := executable == "{envpython}"
	if !envPython && !pythonInstallExecutable.MatchString(executable) {
		return nil, !strings.ContainsAny(executable, toxNonliteral) && !strings.HasSuffix(executable, ":")
	}
	if envPython || strings.HasPrefix(executable, "python") {
		if len(args) < 2 {
			return nil, true
		}
		if args[1] != "-m" {
			return nil, !envPython || !strings.ContainsAny(args[1], toxNonliteral)
		}
		if len(args) < 3 {
			return nil, true
		}
		if args[2] != "pip" {
			return nil, !strings.ContainsAny(args[2], toxNonliteral)
		}
		args = args[2:]
	}
	if len(args) < 2 {
		return nil, true
	}
	if args[1] != "install" {
		return nil, !strings.ContainsAny(args[1], toxNonliteral)
	}
	if strings.ContainsAny(value, toxNonliteral) {
		return nil, false
	}

	var deps []DependencyReference
	complete, options := true, true
	for i := 2; i < len(args); i++ {
		arg := args[i]
		if options && arg == "--dry-run" {
			return nil, true
		}
		if options && arg == "--" {
			options = false
			continue
		}
		if options && strings.HasPrefix(arg, "-") {
			if toxPipFlags.consumed(arg) == 1 {
				continue
			}
			n := toxPipFileOptions.consumed(arg)
			if !toxPipFileOperand(args[i:], n) {
				return nil, false
			}
			complete = false
			i += n - 1
			continue
		}
		dep, ok := toxRequirement(arg)
		if !ok {
			return nil, false
		}
		deps = append(deps, dep)
	}
	return deps, complete
}

func toxPipFileOperand(args []string, consumed int) bool {
	switch consumed {
	case 1:
		flag := args[0]
		if strings.HasPrefix(flag, "--") {
			_, target, _ := strings.Cut(flag, "=")
			return toxPipFilePath.MatchString(target)
		}
		return toxPipFilePath.MatchString(strings.TrimPrefix(flag[2:], "="))
	case 2:
		return len(args) >= 2 && toxPipFilePath.MatchString(args[1])
	default:
		return false
	}
}
