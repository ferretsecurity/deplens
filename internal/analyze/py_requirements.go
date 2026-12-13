package analyze

import (
	"bytes"
	"fmt"
	"iter"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"unicode"

	"github.com/git-pkgs/vers"
	textunicode "golang.org/x/text/encoding/unicode"
)

type pyRequirementsMatcherConfig struct {
	RequireVersionConstraint bool `yaml:"require-version-constraint"`
	RequireCompiledLock      bool `yaml:"require-compiled-lock"`
	RequireAnnotatedLock     bool `yaml:"require-annotated-lock"`
}

type pyRequirementsMatcher struct {
	requireVersionConstraint bool
	requireCompiledLock      bool
	requireAnnotatedLock     bool
}

var pyRequirementConstraintPattern = regexp.MustCompile(`^(===|==|!=|~=|<=|>=|<|>)\s*([^\s,;()]+)$`)

var pyRequirementNamePattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?$`)

var pyRequirementCompatibleReleasePattern = regexp.MustCompile(`^[0-9]+(?:![0-9]+)?\.[0-9]`)

func newPyRequirementsMatcher(raw pyRequirementsMatcherConfig) (sourceAnalyzer, error) {
	return pyRequirementsMatcher{
		requireVersionConstraint: raw.RequireVersionConstraint,
		requireCompiledLock:      raw.RequireCompiledLock,
		requireAnnotatedLock:     raw.RequireAnnotatedLock,
	}, nil
}

func (m pyRequirementsMatcher) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	if m.requireCompiledLock {
		decoded, err := decodePyRequirementsContent(content)
		if err != nil || !isCompiledPyRequirementsLock(decoded) {
			return sourceAnalyzerResult{}, nil
		}
		content = decoded
	}
	if m.requireAnnotatedLock {
		decoded, err := decodePyRequirementsContent(content)
		if err != nil {
			return sourceAnalyzerResult{}, nil
		}
		deps := annotatedPyRequirementsPins(string(decoded))
		if len(deps) == 0 {
			return sourceAnalyzerResult{}, nil
		}
		return sourceAnalyzerResult{Recognized: true, Analysis: completeAnalysis(deps), Dependencies: deps}, nil
	}
	deps, diagnosticMessages := m.collectDependencies(path, content, map[string]bool{})
	if m.requireVersionConstraint && !slices.ContainsFunc(deps, func(dep DependencyReference) bool {
		return dep.OriginKind == OriginRegistry && dep.VersionConstraint != "" && dep.Attributes["editable"] == ""
	}) {
		return sourceAnalyzerResult{}, nil
	}
	if len(deps) > 0 {
		diagnostics := diagnosticsFromMessages(DiagnosticWarning, "included-requirement-unreadable", diagnosticMessages)
		for _, dep := range deps {
			if dep.Name == "" && dep.OriginKind == "" {
				diagnostics = append(diagnostics, Diagnostic{
					Severity: DiagnosticWarning,
					Code:     "unsupported-python-requirement",
					Message:  fmt.Sprintf("could not classify Python requirement %q", dep.Raw),
				})
			}
		}
		return sourceAnalyzerResult{
			Dependencies: deps,
			Analysis: SourceAnalysis{
				Presence: PresencePresent,
				Extraction: func() ExtractionState {
					if len(diagnostics) > 0 {
						return ExtractionPartial
					}
					return ExtractionComplete
				}(),
			},
			Diagnostics: diagnostics,
			Recognized:  true,
		}, nil
	}
	if len(diagnosticMessages) > 0 {
		return sourceAnalyzerResult{
			Analysis:    failedAnalysis(),
			Diagnostics: diagnosticsFromMessages(DiagnosticError, "included-requirement-unreadable", diagnosticMessages),
			Recognized:  true,
		}, nil
	}
	return sourceAnalyzerResult{
		Analysis:   completeAnalysis(nil),
		Recognized: true,
	}, nil
}

func decodePyRequirementsContent(content []byte) ([]byte, error) {
	if bytes.HasPrefix(content, []byte{0xff, 0xfe}) || bytes.HasPrefix(content, []byte{0xfe, 0xff}) {
		return textunicode.UTF16(textunicode.LittleEndian, textunicode.ExpectBOM).NewDecoder().Bytes(content)
	}
	return content, nil
}

func (m pyRequirementsMatcher) collectDependencies(path string, content []byte, active map[string]bool) ([]DependencyReference, []string) {
	content, err := decodePyRequirementsContent(content)
	if err != nil {
		return nil, []string{fmt.Sprintf("could not decode requirements file %q: %v", path, err)}
	}
	var dependencies []DependencyReference
	diagnosticMessages := make([]string, 0)

	cleanPath := filepath.Clean(path)
	active[cleanPath] = true
	defer delete(active, cleanPath)

	for line := range pyRequirementsLines(string(content)) {
		line = strings.TrimSpace(line)
		trimmed := stripPyRequirementsComment(line)
		if trimmed == "" {
			continue
		}
		if includeTarget, ok := parsePyRequirementsInclude(trimmed); ok {
			includedPath := filepath.Clean(filepath.Join(filepath.Dir(cleanPath), includeTarget))
			if active[includedPath] {
				diagnosticMessages = append(diagnosticMessages, fmt.Sprintf("detected requirements include cycle for %q via %q", includedPath, includeTarget))
				continue
			}

			includedContent, err := os.ReadFile(includedPath)
			if err != nil {
				diagnosticMessages = append(diagnosticMessages, fmt.Sprintf("could not read included requirements file %q: %v", includeTarget, err))
				continue
			}

			includedDependencies, includedDiagnostics := m.collectDependencies(includedPath, includedContent, active)
			dependencies = append(dependencies, includedDependencies...)
			diagnosticMessages = append(diagnosticMessages, includedDiagnostics...)
			continue
		}
		_, editable := pyRequirementsEditableTarget(trimmed)
		if strings.HasPrefix(trimmed, "-") && !editable {
			continue
		}
		dependencies = append(dependencies, parsePyRequirementsDependency(strings.Clone(line)))
	}

	return dependencies, diagnosticMessages
}

// pyRequirementsLines joins continuations and preserves the indentation of
// each logical line so the compiled lock guard can reject indented examples.
func pyRequirementsLines(content string) iter.Seq[string] {
	return func(yield func(string) bool) {
		var current strings.Builder
		for line := range strings.SplitSeq(content, "\n") {
			line = strings.TrimRight(strings.TrimSuffix(line, "\r"), " \t")
			part, continued := strings.CutSuffix(line, `\`)
			if current.Len() == 0 {
				if !continued {
					if !yield(part) {
						return
					}
					continue
				}
				current.WriteString(strings.TrimRightFunc(part, unicode.IsSpace))
			} else if part := strings.TrimSpace(part); part != "" {
				current.WriteByte(' ')
				current.WriteString(part)
			}
			if !continued {
				if !yield(current.String()) {
					return
				}
				current.Reset()
			}
		}
		if current.Len() > 0 {
			yield(current.String())
		}
	}
}

func parsePyRequirementsInclude(line string) (string, bool) {
	for _, prefix := range []string{"-r", "--requirement", "--requirements"} {
		if line == prefix {
			return "", false
		}
		if strings.HasPrefix(line, prefix+" ") || strings.HasPrefix(line, prefix+"\t") {
			target := strings.TrimSpace(line[len(prefix):])
			return target, target != ""
		}
		if strings.HasPrefix(line, prefix+"=") {
			target := strings.TrimSpace(line[len(prefix)+1:])
			return target, target != ""
		}
	}
	return "", false
}

func pyRequirementsEditableTarget(line string) (string, bool) {
	for _, prefix := range []string{"-e", "--editable"} {
		if strings.HasPrefix(line, prefix+" ") || strings.HasPrefix(line, prefix+"\t") || strings.HasPrefix(line, prefix+"=") {
			return strings.TrimSpace(line[len(prefix)+1:]), true
		}
	}
	return line, false
}

func parsePyRequirementsDependency(raw string) DependencyReference {
	declaration, options := splitPyRequirementsOptions(stripPyRequirementsComment(raw))
	attributes, valid := parsePyRequirementsOptions(options)
	if !valid {
		return DependencyReference{Raw: raw}
	}
	declaration, editable := pyRequirementsEditableTarget(declaration)
	if editable {
		attributes["editable"] = "true"
	}
	parsed := parsePythonDependencySource(declaration)
	if editable && parsed.originKind == "" && declaration != "" && !strings.ContainsAny(declaration, " \t@;=") {
		parsed = pep508Dependency{originKind: OriginPath, attributes: map[string]string{"source_path": declaration}}
	}
	if parsed.originKind == "" {
		parsed = parsePEP508Dep(declaration)
		if !validPyRequirementsDeclaration(parsed, declaration) {
			return DependencyReference{Raw: raw}
		}
	}
	if parsed.originKind == "" {
		parsed.originKind = OriginRegistry
	}
	for key, value := range parsed.attributes {
		attributes[key] = value
	}
	if len(attributes) == 0 {
		attributes = nil
	}
	return DependencyReference{Raw: raw, Name: parsed.name, VersionConstraint: parsed.versionConstraint, OriginKind: parsed.originKind, Attributes: attributes}
}

func validPyRequirementsDeclaration(parsed pep508Dependency, declaration string) bool {
	if !pyRequirementNamePattern.MatchString(parsed.name) {
		return false
	}
	if marker := parsed.attributes["marker"]; marker != "" && validatePEP508Marker(marker) != nil {
		return false
	}
	rest := strings.TrimSpace(strings.TrimPrefix(declaration, parsed.name))
	if strings.HasPrefix(rest, "[") {
		close := strings.IndexByte(rest, ']')
		if close < 0 {
			return false
		}
		if extras := strings.TrimSpace(rest[1:close]); extras != "" {
			for _, extra := range strings.Split(extras, ",") {
				if !pyRequirementNamePattern.MatchString(strings.TrimSpace(extra)) {
					return false
				}
			}
		}
		rest = strings.TrimSpace(rest[close+1:])
	}
	if parsed.originKind != "" {
		return strings.HasPrefix(rest, "@")
	}
	constraint, marker := splitPEP508Marker(rest)
	if strings.Contains(rest, ";") && marker == "" {
		return false
	}
	if constraint == "" {
		return rest == "" || strings.HasPrefix(rest, ";")
	}
	if strings.HasPrefix(constraint, "(") && strings.HasSuffix(constraint, ")") {
		constraint = strings.TrimSpace(constraint[1 : len(constraint)-1])
	}
	for _, clause := range strings.Split(strings.TrimSuffix(strings.TrimSpace(constraint), ","), ",") {
		parts := pyRequirementConstraintPattern.FindStringSubmatch(strings.TrimSpace(clause))
		if parts == nil {
			return false
		}
		if parts[1] != "===" {
			if strings.HasSuffix(parts[2], ".*") && parts[1] != "==" && parts[1] != "!=" {
				return false
			}
			version, err := vers.NormalizeWithScheme(strings.TrimSuffix(parts[2], ".*"), "pypi")
			if err != nil || parts[1] == "~=" && !pyRequirementCompatibleReleasePattern.MatchString(version) {
				return false
			}
		}
	}
	return true
}

func splitPyRequirementsOptions(line string) (string, string) {
	var quote byte
	for i := 0; i < len(line); i++ {
		if quote != 0 && line[i] == '\\' && i+1 < len(line) {
			i++
			continue
		}
		if line[i] == '\'' || line[i] == '"' {
			if quote == 0 {
				quote = line[i]
			} else if quote == line[i] {
				quote = 0
			}
		}
		if quote == 0 && i > 0 && (line[i-1] == ' ' || line[i-1] == '\t') && strings.HasPrefix(line[i:], "--") {
			return strings.TrimSpace(line[:i]), line[i:]
		}
	}
	return line, ""
}

func parsePyRequirementsOptions(options string) (map[string]string, bool) {
	attributes := make(map[string]string)
	words, valid := splitPyRequirementsOptionWords(options)
	if !valid {
		return nil, false
	}
	for i := 0; i < len(words); i++ {
		key, value, assigned := strings.Cut(words[i], "=")
		switch key {
		case "--hash", "--config-settings", "--global-option", "--install-option":
		default:
			return nil, false
		}
		if !assigned {
			i++
			if i >= len(words) || strings.HasPrefix(words[i], "--") {
				return nil, false
			}
			value = words[i]
		}
		if value == "" {
			return nil, false
		}
		if key == "--hash" {
			algorithm, digest, ok := strings.Cut(value, ":")
			if !ok || algorithm == "" || digest == "" {
				return nil, false
			}
			if attributes["hashes"] != "" {
				attributes["hashes"] += ","
			}
			attributes["hashes"] += value
		}
	}
	return attributes, true
}

func splitPyRequirementsOptionWords(options string) ([]string, bool) {
	var words []string
	var word strings.Builder
	var quote byte
	started := false
	for i := 0; i < len(options); i++ {
		c := options[i]
		switch {
		case c == '\\' && quote != '\'':
			if i+1 == len(options) {
				return nil, false
			}
			next := options[i+1]
			if quote == '"' && next != '\\' && next != '"' && next != '$' && next != '`' {
				word.WriteByte(c)
			} else {
				i++
				word.WriteByte(next)
			}
			started = true
		case quote != 0:
			if c == quote {
				quote = 0
			} else {
				word.WriteByte(c)
			}
		case c == '\'' || c == '"':
			quote = c
			started = true
		case c == ' ' || c == '\t':
			if started {
				words = append(words, word.String())
				word.Reset()
				started = false
			}
		default:
			word.WriteByte(c)
			started = true
		}
	}
	if started {
		words = append(words, word.String())
	}
	return words, quote == 0
}
