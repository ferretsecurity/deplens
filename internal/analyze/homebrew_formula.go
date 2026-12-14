package analyze

import (
	"fmt"
	"net/url"
	"path"
	"regexp"
	"strings"
)

type homebrewFormulaConfig struct{}
type homebrewFormulaParser struct{}

func newHomebrewFormulaParser(homebrewFormulaConfig) (sourceAnalyzer, error) {
	return homebrewFormulaParser{}, nil
}

var (
	formulaClass   = regexp.MustCompile(`^class\s+[A-Za-z0-9_]+\s*<\s*Formula\s*(?:#.*)?$`)
	formulaField   = regexp.MustCompile(`^([ \t]+)(url|depends_on)\s+(.+)$`)
	formulaLiteral = regexp.MustCompile(`^(?:"([^"\\]+)"|'([^'\\]+)')(.*)$`)
	formulaArchive = regexp.MustCompile(`^/([^/]+/[^/]+)/(?:archive/(?:refs/tags/)?([^/]+)\.(?:tar\.(?:gz|bz2|xz)|zip)|releases/download/([^/]+)/[^/]+)$`)
	formulaNPM     = regexp.MustCompile(`^/((?:@[^/]+/)?[^/]+)/-/([^/]+)\.tgz$`)
)

func (homebrewFormulaParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var messages []string
	inClass := false
	indent := ""
	for i, line := range strings.Split(string(content), "\n") {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if !inClass {
			if !formulaClass.MatchString(line) {
				return sourceAnalyzerResult{}, nil
			}
			inClass = true
			continue
		}
		if len(line) == len(strings.TrimLeft(line, " \t")) {
			break
		}
		if indent == "" {
			indent = line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		}
		field := formulaField.FindStringSubmatch(line)
		if field == nil {
			continue
		}
		if field[1] != indent {
			if field[2] == "depends_on" {
				messages = append(messages, fmt.Sprintf("line %d: nested dependency declaration", i+1))
			}
			continue
		}
		literal := formulaLiteral.FindStringSubmatch(field[3])
		if literal == nil || strings.Contains(literal[1], "#{") {
			messages = append(messages, fmt.Sprintf("line %d: expected a literal %s argument", i+1, field[2]))
			continue
		}
		value := literal[1] + literal[2]
		suffix := strings.TrimSpace(literal[3])
		if suffix != "" && !strings.HasPrefix(suffix, "#") && !strings.HasPrefix(suffix, ",") && !strings.HasPrefix(suffix, "=>") {
			messages = append(messages, fmt.Sprintf("line %d: unsupported %s expression", i+1, field[2]))
			continue
		}
		if field[2] == "url" {
			dep, ok := formulaSource(value)
			if ok {
				deps = append(deps, dep)
			} else {
				messages = append(messages, fmt.Sprintf("line %d: unsupported source URL", i+1))
			}
			continue
		}
		dep := homebrewBrewfileReference("depends_on", value, "")
		if strings.HasPrefix(suffix, "=>") {
			qualifier := strings.TrimSpace(strings.TrimPrefix(suffix, "=>"))
			switch {
			case strings.HasPrefix(qualifier, ":build"):
				dep.Scope = ScopeBuild
			case strings.HasPrefix(qualifier, ":test"):
				dep.Scope = ScopeTest
			case strings.HasPrefix(qualifier, ":optional"):
				dep.Scope = ScopeOptional
			default:
				dep.Scope = ""
			}
		}
		deps = append(deps, dep)
	}
	if !inClass {
		return sourceAnalyzerResult{}, nil
	}
	if len(deps) == 0 && len(messages) == 0 {
		return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, messages), nil
}

func formulaSource(raw string) (DependencyReference, bool) {
	u, err := url.Parse(raw)
	if err != nil || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" {
		return DependencyReference{}, false
	}
	dep := DependencyReference{Raw: raw, SourceGroup: "url", OriginKind: OriginURL, Scope: ScopeBuild, Relationship: RelationshipInconclusive, Attributes: map[string]string{"source_url": raw}}
	switch strings.ToLower(u.Host) {
	case "github.com":
		if m := formulaArchive.FindStringSubmatch(u.Path); m != nil {
			dep.PackageType = "github"
			dep.Name = m[1]
			dep.Version = m[2] + m[3]
		}
	case "registry.npmjs.org":
		if m := formulaNPM.FindStringSubmatch(u.Path); m != nil {
			if version, ok := strings.CutPrefix(m[2], path.Base(m[1])+"-"); ok && packageLockExactVersion(version) {
				dep.Name = m[1]
				dep.PackageType = "npm"
				dep.Version = version
			}
		}
	}
	return dep, true
}
