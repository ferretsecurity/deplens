package analyze

import (
	"regexp"
	"strings"
)

type typstParser struct{}

func newTypstParser(struct{}) (sourceAnalyzer, error) { return typstParser{}, nil }

var (
	typstDirective = regexp.MustCompile(`^#(import|include)[ \t]+"([^"\\]+)"`)
	typstPackage   = regexp.MustCompile(`^@(preview/[a-zA-Z0-9][a-zA-Z0-9_-]*):([0-9]+\.[0-9]+\.[0-9]+)$`)
	typstPath      = regexp.MustCompile(`^/?(?:[\w.-]+/)*[\w.-]+\.typ$`)
)

func (typstParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var state typstState
	for line := range strings.SplitSeq(strings.TrimPrefix(string(content), "\uFEFF"), "\n") {
		text := strings.TrimSpace(line)
		if state == (typstState{}) && strings.HasPrefix(text, "#") {
			if match := typstDirective.FindStringSubmatch(text); match != nil {
				if dep, ok := typstDependency(match[1], match[2], strings.TrimSpace(text[len(match[0]):])); ok {
					deps = append(deps, dep)
				}
			}
		}
		state.consume(line)
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, nil), nil
}

func typstDependency(kind, raw, tail string) (DependencyReference, bool) {
	if tail != "" && !strings.HasPrefix(tail, "//") && !strings.HasPrefix(tail, ";") &&
		!(kind == "import" && (strings.HasPrefix(tail, ":") || strings.HasPrefix(tail, "as "))) {
		return DependencyReference{}, false
	}
	dep := DependencyReference{Raw: raw, PackageType: "generic", SourceGroup: kind, Relationship: RelationshipDirect, Scope: ScopeBuild}
	if m := typstPackage.FindStringSubmatch(raw); m != nil && kind == "import" {
		dep.Name, dep.Version, dep.OriginKind = m[1], m[2], OriginRegistry
	} else if typstPath.MatchString(raw) {
		dep.OriginKind = OriginPath
		dep.Attributes = map[string]string{"source_path": raw}
	} else {
		return DependencyReference{}, false
	}
	return dep, true
}

// Block comments nest. A raw span ends only at a matching backtick run.
type typstState struct {
	comments, ticks int
	quoted          bool
}

func (s *typstState) consume(line string) {
	for len(line) > 0 {
		switch {
		case s.comments > 0:
			switch {
			case strings.HasPrefix(line, "/*"):
				s.comments++
				line = line[2:]
			case strings.HasPrefix(line, "*/"):
				s.comments--
				line = line[2:]
			default:
				line = line[1:]
			}
		case !s.quoted && line[0] == '\x60':
			rest := strings.TrimLeft(line, "\x60")
			count := len(line) - len(rest)
			if s.ticks == 0 {
				s.ticks = count
			} else if s.ticks == count {
				s.ticks = 0
			}
			line = rest
		case s.ticks > 0:
			line = line[1:]
		case line[0] == '\\' && len(line) > 1:
			line = line[2:]
		case line[0] == '"':
			s.quoted = !s.quoted
			line = line[1:]
		case s.quoted:
			line = line[1:]
		case strings.HasPrefix(line, "//"):
			return
		case strings.HasPrefix(line, "/*"):
			s.comments++
			line = line[2:]
		default:
			line = line[1:]
		}
	}
}
