package analyze

import (
	"fmt"
	"strings"
)

type elixirMixLockConfig struct{}
type elixirMixLockParser struct{}

func newElixirMixLockParser(elixirMixLockConfig) (sourceAnalyzer, error) {
	return elixirMixLockParser{}, nil
}

func (elixirMixLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	entries, err := mixLockParts(strings.TrimSpace(string(content)), "%{", "}")
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Mix lockfile %q: %w", path, err)
	}
	dependencies := make([]DependencyReference, 0, len(entries))
	warnings := make([]string, 0)
	for _, entry := range entries {
		dependency, err := mixLockReference(entry)
		if err != nil {
			warnings = append(warnings, err.Error())
			continue
		}
		dependencies = append(dependencies, dependency)
	}
	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, warnings), nil
}

func mixLockReference(entry string) (DependencyReference, error) {
	// Mix writes atom keys as quoted keyword keys, for example "plug": {...}.
	keyEnd := strings.Index(entry, ":")
	if strings.HasPrefix(entry, "\"") {
		_, end, err := elixirMixString([]byte(entry), 0)
		if err != nil {
			return DependencyReference{}, err
		}
		keyEnd = end
	}
	if keyEnd < 0 || keyEnd >= len(entry) || entry[keyEnd] != ':' {
		return DependencyReference{}, fmt.Errorf("unsupported Mix lock entry: %s", entry)
	}
	name, ok := mixLockString(entry[:keyEnd])
	if !ok {
		return DependencyReference{}, fmt.Errorf("unsupported Mix lock key: %s", entry[:keyEnd])
	}
	parts, err := mixLockParts(strings.TrimSpace(entry[keyEnd+1:]), "{", "}")
	if err != nil {
		return DependencyReference{}, fmt.Errorf("%s: %w", name, err)
	}
	dependency := DependencyReference{Name: name, Relationship: RelationshipInconclusive}
	if len(parts) < 3 {
		return DependencyReference{}, fmt.Errorf("%s: incomplete lock tuple", name)
	}
	version, ok := mixLockString(parts[2])
	if !ok {
		return DependencyReference{}, fmt.Errorf("%s: expected literal locked version or revision", name)
	}
	switch parts[0] {
	case ":hex":
		packageName := strings.TrimPrefix(parts[1], ":")
		if strings.HasPrefix(parts[1], ":") && !strings.HasPrefix(packageName, "\"") {
			for _, char := range packageName {
				if !isElixirMixIdentifierPart(char) {
					return DependencyReference{}, fmt.Errorf("%s: invalid Hex package atom", name)
				}
			}
		} else {
			packageName, ok = mixLockString(packageName)
			if !ok {
				return DependencyReference{}, fmt.Errorf("%s: expected literal Hex package name", name)
			}
		}
		if packageName == "" {
			return DependencyReference{}, fmt.Errorf("%s: empty Hex package name", name)
		}
		dependency.Name = packageName
		dependency.PackageType = "hex"
		dependency.OriginKind = OriginRegistry
	case ":git":
		url, ok := mixLockString(parts[1])
		if !ok || len(parts) != 4 {
			return DependencyReference{}, fmt.Errorf("%s: invalid Git lock tuple", name)
		}
		dependency.OriginKind = OriginGit
		dependency.Attributes = map[string]string{"source_url": url, "source_ref": version, "source_ref_kind": "revision"}
	default:
		return DependencyReference{}, fmt.Errorf("%s: unsupported Mix lock source %s", name, parts[0])
	}
	dependency.Version = version
	dependency.Raw = dependency.Name + "@" + version
	return dependency, nil
}

func mixLockString(text string) (string, bool) {
	if !strings.HasPrefix(text, "\"") || strings.Contains(text, "#{") || strings.Contains(text, "\\") {
		return "", false
	}
	value, end, err := elixirMixString([]byte(text), 0)
	return value, err == nil && end == len(text) && value != ""
}

// Split only at the enclosing collection's commas. Strings and comments cannot
// introduce delimiters, and nested dependency tuples stay inside their entry.
func mixLockParts(text, open, close string) ([]string, error) {
	var cleaned strings.Builder
	quoted, escaped, comment := false, false, false
	for _, char := range text {
		if comment {
			if char == '\n' {
				comment = false
				cleaned.WriteRune(char)
			}
			continue
		}
		if !quoted && char == '#' {
			comment = true
			continue
		}
		cleaned.WriteRune(char)
		if escaped {
			escaped = false
			continue
		}
		if quoted && char == '\\' {
			escaped = true
			continue
		}
		if char == '"' {
			quoted = !quoted
		}
	}
	text = strings.TrimSpace(cleaned.String())
	if quoted || !strings.HasPrefix(text, open) || !strings.HasSuffix(text, close) {
		return nil, fmt.Errorf("expected complete %s...%s literal", open, close)
	}
	text = text[len(open) : len(text)-len(close)]
	parts := make([]string, 0)
	stack := make([]rune, 0)
	start := 0
	quoted, escaped = false, false
	for index, char := range text {
		if escaped {
			escaped = false
			continue
		}
		if quoted && char == '\\' {
			escaped = true
			continue
		}
		if char == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch char {
		case '{', '[', '(':
			stack = append(stack, char)
		case '}', ']', ')':
			if len(stack) == 0 {
				return nil, fmt.Errorf("unexpected closing delimiter")
			}
			opening := stack[len(stack)-1]
			if (char == '}' && opening != '{') || (char == ']' && opening != '[') || (char == ')' && opening != '(') {
				return nil, fmt.Errorf("mismatched delimiters")
			}
			stack = stack[:len(stack)-1]
		case ',':
			if len(stack) == 0 {
				part := strings.TrimSpace(text[start:index])
				if part == "" {
					return nil, fmt.Errorf("empty lock entry")
				}
				parts = append(parts, part)
				start = index + 1
			}
		}
	}
	if quoted || len(stack) != 0 {
		return nil, fmt.Errorf("unterminated lock literal")
	}
	if part := strings.TrimSpace(text[start:]); part != "" {
		parts = append(parts, part)
	}
	return parts, nil
}
