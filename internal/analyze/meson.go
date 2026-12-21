package analyze

import (
	"regexp"
	"strings"
)

type mesonParser struct{}

var (
	mesonStatement          = regexp.MustCompile(`(?m)^[ \t]*(?:((?:if|foreach|endif|endforeach|set_variable|unset_variable|subdir)\b)|([A-Za-z_]\w*)[ \t]*(\+?=))`)
	mesonDependencyCall     = regexp.MustCompile(`(?m)(?:^|[^A-Za-z0-9_.])dependency\s*\(`)
	mesonFindLibraryCall    = regexp.MustCompile(`(?m)\b[A-Za-z_][A-Za-z0-9_]*\s*\.\s*find_library\s*\(`)
	mesonPythonInstallation = regexp.MustCompile(`(?m)^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*import\s*\(\s*['"]python['"]\s*\)\s*\.\s*find_installation\s*\(`)
	mesonVersionArgument    = regexp.MustCompile(`^\s*version\s*:`)
)

func newMesonParser(mesonMatcherConfig) (sourceAnalyzer, error) {
	return mesonParser{}, nil
}

func (mesonParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	source := mesonMask(string(content), false)
	code := mesonMask(source, true)
	dependencies := make([]DependencyReference, 0)
	seen := make(map[string]struct{})

	var incomplete []string
	names := make(map[string]string)
	statements := mesonStatement.FindAllStringSubmatchIndex(code, -1)
	depth := 0
	for _, match := range mesonDependencyCall.FindAllStringIndex(code, -1) {
		for len(statements) > 0 && statements[0][1] <= match[0] {
			st := statements[0]
			statements = statements[1:]
			if st[2] >= 0 {
				switch code[st[2]:st[3]] {
				case "set_variable", "unset_variable", "subdir":
					clear(names)
				case "foreach":
					clear(names)
					depth++
				case "if":
					depth++
				default:
					depth--
				}
				continue
			}
			key := code[st[4]:st[5]]
			delete(names, key)
			if depth != 0 || code[st[6]:st[7]] != "=" {
				continue
			}
			rhs, _, _ := strings.Cut(source[st[1]:], "\n")
			rhs = strings.TrimSpace(rhs)
			if len(rhs) > 0 && mesonStringEnd(rhs, 0) == len(rhs) {
				names[key], _ = mesonFirstStringArgument(rhs)
			}
		}
		openParen := match[0] + strings.LastIndexByte(source[match[0]:match[1]], '(')
		body, ok := mesonCallBody(source, openParen)
		if !ok {
			continue
		}
		name, ok := mesonFirstStringArgument(body)
		if !ok {
			arg, _, _ := strings.Cut(body, ",")
			name = names[strings.TrimSpace(arg)]
			if name == "" {
				incomplete = append(incomplete, "dependency() name could not be resolved")
				continue
			}
		}
		dependency := mesonDependency(name, "dependency", body)
		key := dependency.SourceGroup + "\x00" + dependency.Name + "\x00" + dependency.VersionConstraint
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	for _, match := range mesonFindLibraryCall.FindAllStringIndex(code, -1) {
		openParen := match[0] + strings.LastIndexByte(source[match[0]:match[1]], '(')
		body, ok := mesonCallBody(source, openParen)
		if !ok {
			continue
		}
		name, ok := mesonFirstStringArgument(body)
		if !ok {
			continue
		}
		dependency := mesonDependency(name, "find_library", "")
		key := dependency.SourceGroup + "\x00" + dependency.Name
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	for _, indices := range mesonPythonInstallation.FindAllStringSubmatchIndex(source, -1) {
		name := source[indices[2]:indices[3]]
		if code[indices[2]:indices[3]] != name {
			continue
		}
		pythonDependency := regexp.MustCompile(`(?m)\b` + regexp.QuoteMeta(name) + `\s*\.\s*dependency\s*\(\s*\)`)
		if !pythonDependency.MatchString(code) {
			continue
		}
		dependency := mesonDependency("python", "dependency", "")
		key := dependency.SourceGroup + "\x00" + dependency.Name
		dependencies = appendUniqueDependency(dependencies, seen, key, dependency)
	}

	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func mesonDependency(name, group, body string) DependencyReference {
	dependency := DependencyReference{
		Raw:          name,
		Name:         name,
		SourceGroup:  group,
		Relationship: RelationshipDirect,
		Scope:        ScopeRuntime,
	}
	if version := mesonStaticVersion(body); version != "" {
		dependency.Raw += "@" + version
		dependency.VersionConstraint = version
	}
	return dependency
}

func mesonStaticVersion(body string) string {
	code := mesonMask(body, true)
	depth, start := 0, 0
	for index := 0; index <= len(code); index++ {
		if index < len(code) {
			switch code[index] {
			case '(', '[', '{':
				depth++
			case ')', ']', '}':
				depth--
			}
			if depth != 0 || code[index] != ',' {
				continue
			}
		}
		match := mesonVersionArgument.FindStringIndex(code[start:index])
		if match != nil {
			return mesonLiteralVersion(strings.TrimSpace(body[start+match[1] : index]))
		}
		start = index + 1
	}
	return ""
}

func mesonLiteralVersion(value string) string {
	if len(value) == 0 {
		return ""
	}
	if value[0] != '[' {
		if mesonStringEnd(value, 0) != len(value) {
			return ""
		}
		version, _ := mesonFirstStringArgument(value)
		return version
	}
	var versions []string
	value = strings.TrimSpace(value[1:])
	for len(value) > 0 && value[0] != ']' {
		end := mesonStringEnd(value, 0)
		if end == 0 {
			return ""
		}
		versions = append(versions, value[:end])
		value = strings.TrimSpace(value[end:])
		if len(value) == 0 {
			return ""
		}
		if value[0] == ']' {
			break
		}
		if value[0] != ',' {
			return ""
		}
		value = strings.TrimSpace(value[1:])
	}
	if value != "]" || len(versions) == 0 {
		return ""
	}
	return "[" + strings.Join(versions, ", ") + "]"
}

func mesonFirstStringArgument(body string) (string, bool) {
	trimmed := strings.TrimSpace(body)
	end := mesonStringEnd(trimmed, 0)
	if end == 0 {
		return "", false
	}
	width := 1
	if strings.HasPrefix(trimmed, strings.Repeat(trimmed[:1], 3)) {
		width = 3
	}
	return trimmed[width : end-width], true
}

// mesonStringEnd returns the byte after a complete quoted literal, or zero.
func mesonStringEnd(source string, start int) int {
	if start >= len(source) || (source[start] != '\'' && source[start] != '"') {
		return 0
	}
	width := 1
	if strings.HasPrefix(source[start:], strings.Repeat(source[start:start+1], 3)) {
		width = 3
	}
	delimiter := source[start : start+width]
	for index := start + width; index < len(source); index++ {
		if source[index] == '\\' {
			index++
			continue
		}
		if strings.HasPrefix(source[index:], delimiter) {
			return index + width
		}
	}
	return 0
}

func mesonCallBody(source string, openParen int) (string, bool) {
	depth := 1
	for index := openParen + 1; index < len(source); index++ {
		if source[index] == '\'' || source[index] == '"' {
			end := mesonStringEnd(source, index)
			if end == 0 {
				return "", false
			}
			index = end - 1
			continue
		}
		switch source[index] {
		case '(':
			depth++
		case ')':
			depth--
			if depth == 0 {
				return source[openParen+1 : index], true
			}
		}
	}
	return "", false
}

// Keep byte offsets stable so matches in code refer back to original literals.
func mesonMask(source string, maskStrings bool) string {
	output := []byte(source)
	for index := 0; index < len(source); index++ {
		end := index
		if source[index] == '\'' || source[index] == '"' {
			end = mesonStringEnd(source, index)
			if end == 0 {
				end = len(source)
			}
			if !maskStrings {
				index = end - 1
				continue
			}
		} else if source[index] == '#' {
			for end < len(source) && source[end] != '\n' {
				end++
			}
		} else {
			continue
		}
		for current := index; current < end; current++ {
			if output[current] != '\n' && output[current] != '\r' {
				output[current] = ' '
			}
		}
		index = end - 1
	}
	return string(output)
}
