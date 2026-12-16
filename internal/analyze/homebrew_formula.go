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
	formulaClass         = regexp.MustCompile(`^class\s+[A-Za-z0-9_]+\s*<\s*Formula\s*(?:#.*)?$`)
	formulaField         = regexp.MustCompile(`^([ \t]+)(url|depends_on)\s+(.+)$`)
	formulaLiteral       = regexp.MustCompile(`^(?:"([^"\\]+)"|'([^'\\]+)')(.*)$`)
	formulaArchive       = regexp.MustCompile(`^/([^/]+/[^/]+)/(?:archive/(?:refs/tags/)?([^/]+)\.(?:tar\.(?:gz|bz2|xz)|zip)|releases/download/([^/]+)/[^/]+)$`)
	formulaPyPI          = regexp.MustCompile(`^/packages/[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{60}/([A-Za-z0-9]+(?:[_.]+[A-Za-z0-9]+)*)-([0-9]+(?:\.[0-9]+)+)\.tar\.gz$`)
	formulaPyPISeparator = regexp.MustCompile(`[_.]+`)
	formulaCrate         = regexp.MustCompile(`^/crates/([A-Za-z0-9_][A-Za-z0-9_-]*)/([A-Za-z0-9_-]+)-([0-9]+\.[0-9]+\.[0-9]+)\.crate$`)
	formulaNPM           = regexp.MustCompile(`^/((?:@[^/]+/)?[^/]+)/-/([^/]+)\.tgz$`)
)

func (homebrewFormulaParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var messages []string
	inClass := false
	indent := ""
	stableIndent := ""
	inStable := false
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
		leading := line[:len(line)-len(strings.TrimLeft(line, " \t"))]
		if leading == "" {
			break
		}
		if indent == "" {
			indent = leading
		}
		// Only a direct child of a class-level stable block can be its source.
		// Learn its indentation from the first statement, even for nested resources.
		if len(leading) <= len(indent) {
			inStable = leading == indent && trim == "stable do"
			stableIndent = ""
		} else if inStable && stableIndent == "" && strings.HasPrefix(leading, indent) {
			stableIndent = leading
		}
		field := formulaField.FindStringSubmatch(line)
		if field == nil {
			continue
		}
		stableURL := field[2] == "url" && field[1] == stableIndent
		if field[1] != indent && !stableURL {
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
	case "files.pythonhosted.org":
		if m := formulaPyPI.FindStringSubmatch(u.EscapedPath()); m != nil {
			dep.PackageType = "pypi"
			dep.Name = formulaPyPISeparator.ReplaceAllString(strings.ToLower(m[1]), "-")
			dep.Version = m[2]
		}
	case "static.crates.io":
		if m := formulaCrate.FindStringSubmatch(u.EscapedPath()); m != nil && m[1] == m[2] {
			dep.PackageType = "cargo"
			dep.Name = m[1]
			dep.Version = m[3]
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
