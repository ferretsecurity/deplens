package analyze

import (
	"fmt"
	"net/url"
	"path"
	"path/filepath"
	"regexp"
	"strings"
)

type homebrewFormulaConfig struct{}
type homebrewFormulaParser struct{}

func newHomebrewFormulaParser(homebrewFormulaConfig) (sourceAnalyzer, error) {
	return homebrewFormulaParser{}, nil
}

var (
	formulaRequire       = regexp.MustCompile(`^require\s+(?:"[\w./-]+"|'[\w./-]+')\s*(?:#.*)?$`)
	formulaRequirement   = regexp.MustCompile(`^class\s+[A-Z]\w*\s*<\s*Requirement\s*(?:#.*)?$`)
	formulaClass         = regexp.MustCompile(`^class\s+([A-Za-z0-9_]+)\s*<\s*Formula\s*(?:#.*)?$`)
	formulaField         = regexp.MustCompile(`^([ \t]+)(url|depends_on)\s+(.+)$`)
	formulaLiteral       = regexp.MustCompile(`^(?:"([^"\\]+)"|'([^'\\]+)')(.*)$`)
	formulaReleaseName   = regexp.MustCompile(`^[a-z0-9]+(?:-[a-z0-9]+)*$`)
	formulaReleaseSuffix = regexp.MustCompile(`^(?i:[-_](?:v|everywhere-src-)?([0-9]+(?:\.[0-9]+)+)(?:-src|-source|\.src|\.orig)?)\.(?:tar\.(?:gz|xz|bz2|zst|lz)|tgz|zip)$`)
	formulaNestedTag     = regexp.MustCompile(`^/([\w.-]+/[\w.-]+)/archive/refs/tags/([\w.+-]+(?:/[\w.+-]+)+)\.(?:tar\.(?:gz|bz2|xz)|zip)$`)
	formulaGitRepository = regexp.MustCompile(`^/([\w.+-]+(?:/[\w.+-]+)*)\.git$`)
	formulaGitPin        = regexp.MustCompile(`^,\s*tag:\s*"([\w.+/-]+)",\s*revision:\s*"([a-fA-F0-9]{40})"$`)
	formulaArchive       = regexp.MustCompile(`^/([^/]+/[^/]+)/(?:archive/(?:refs/tags/)?([^/]+)\.(?:tar\.(?:gz|bz2|xz)|zip)|releases/download/([^/]+)/[^/]+)$`)
	formulaPyPI          = regexp.MustCompile(`^/packages/[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{60}/([A-Za-z0-9]+(?:[_.]+[A-Za-z0-9]+)*)-([0-9]+(?:\.[0-9]+)+)\.tar\.gz$`)
	formulaPyPISeparator = regexp.MustCompile(`[_.]+`)
	formulaCrate         = regexp.MustCompile(`^/crates/([A-Za-z0-9_][A-Za-z0-9_-]*)/([A-Za-z0-9_-]+)-([0-9]+\.[0-9]+\.[0-9]+)\.crate$`)
	formulaNPM           = regexp.MustCompile(`^/((?:@[^/]+/)?[^/]+)/-/([^/]+)\.tgz$`)
)

func (homebrewFormulaParser) Analyze(file string, content []byte) (sourceAnalyzerResult, error) {
	var deps []DependencyReference
	var messages []string
	inClass, inRequirement := false, false
	var formula string
	indent := ""
	stableIndent := ""
	inStable := false
	lines := strings.Split(string(content), "\n")
	for i, line := range lines {
		trim := strings.TrimSpace(line)
		if trim == "" || strings.HasPrefix(trim, "#") {
			continue
		}
		if !inClass {
			// Requirement helpers precede the formula. Ignore their indented
			// bodies and require a top-level end before accepting a new class.
			if inRequirement {
				if line == "end" {
					inRequirement = false
				} else if line == strings.TrimLeft(line, " \t") {
					return sourceAnalyzerResult{}, nil
				}
				continue
			}
			if formulaRequire.MatchString(line) {
				continue
			}
			if formulaRequirement.MatchString(line) {
				inRequirement = true
				continue
			}
			class := formulaClass.FindStringSubmatch(line)
			if class == nil {
				return sourceAnalyzerResult{}, nil
			}
			inClass = true
			if stem, ok := strings.CutSuffix(filepath.Base(file), ".rb"); ok && strings.EqualFold(strings.ReplaceAll(stem, "-", ""), class[1]) {
				formula = stem
			}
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
			dep, ok := formulaSource(value, formula, suffix == "" && formulaHasChecksum(lines[i+1:], field[1]))
			if ok {
				if strings.HasSuffix(value, ".git") && strings.HasPrefix(suffix, ",") {
					formulaGitSource(&dep, suffix, lines[i+1:])
				}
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

var formulaChecksum = regexp.MustCompile(`^sha256 "[0-9a-f]{64}"$`)

// Only skip adjacent metadata for this URL. A nested resource or another
// declaration cannot supply its checksum.
func formulaHasChecksum(lines []string, indent string) bool {
	for _, line := range lines {
		field, ok := strings.CutPrefix(strings.TrimRight(line, " \t\r"), indent)
		if !ok {
			return false
		}
		if !strings.HasPrefix(field, "mirror ") && !strings.HasPrefix(field, "version ") {
			return formulaChecksum.MatchString(field)
		}
	}
	return false
}

func formulaSource(raw, formula string, hasChecksum bool) (DependencyReference, bool) {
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
		} else if !strings.ContainsAny(raw, "?#%") {
			if m := formulaNestedTag.FindStringSubmatch(u.Path); m != nil && formulaGitPath(m[1]) && formulaGitPath(m[2]) {
				dep.PackageType, dep.Name, dep.Version = "github", m[1], m[2]
			}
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
	default:
		// Only a release archive whose basename agrees with both the class
		// and the formula file identifies a package outside known registries.
		if formulaReleaseName.MatchString(formula) && u.RawQuery == "" && !u.ForceQuery && !strings.Contains(raw, "#") && !strings.HasSuffix(u.Path, "/") {
			// Split at the known formula name so source markers cannot
			// consume part of a hyphenated package name.
			file := path.Base(u.EscapedPath())
			if len(file) > len(formula) && strings.EqualFold(file[:len(formula)], formula) {
				if m := formulaReleaseSuffix.FindStringSubmatch(file[len(formula):]); m != nil {
					dep.Name, dep.Version = formula, m[1]
				}
			}
		}
	}
	if hasChecksum && dep.Name == "" && formulaArtifactMatches(u, raw, formula) {
		dep.Name = formula
	}
	return dep, true
}

const formulaLabel = `[0-9]+(?:\.[0-9]+)*(?:(?:rc|beta|alpha|pre|a|b|p)\d+|[a-z]{1,2})?(?:[-_]\d+)*`
const formulaExtension = `\.(?:tar\.(?:gz|bz2|xz|lz|zst)|tgz|txz|zip|jar)`

var (
	formulaMirrorPath = regexp.MustCompile(`^[\w.-]+(?:/[\w.-]+)*$`)
	formulaArtifact   = regexp.MustCompile(`(?i)^[-_](?:v|src-|bin-)?(` + formulaLabel + `)(-bin|-src|-source|\.src|\.orig|-dist|-complete|-fat)?` + formulaExtension + `$`)
	formulaForge      = regexp.MustCompile(`(?i)^/~?\w[\w.-]*/([\w-]+)/archive/v?\d+\.\d+(?:\.\d+)*(?:-\d+)*` + formulaExtension + `$`)
	formulaSdist      = regexp.MustCompile(`^/packages/[0-9a-f]{2}/[0-9a-f]{2}/[0-9a-f]{60}/([a-z0-9]+(?:[-_][a-z0-9]+)*)-\d+(?:\.\d+)*(?:\.post\d+)?\.tar\.gz$`)
)

// A release label may encode a date or build number. Use it to identify
// the archive without treating it as the formula's package version.
func formulaArtifactMatches(u *url.URL, raw, formula string) bool {
	if !formulaReleaseName.MatchString(formula) || u.Scheme != "https" || u.Port() != "" ||
		strings.ContainsAny(raw, "#%\\") || path.Clean(u.Path) != u.Path || u.ForceQuery {
		return false
	}
	host := strings.ToLower(u.Host)
	file := path.Base(u.Path)
	apacheMirror := host == "www.apache.org" && u.Path == "/dyn/closer.lua"
	if apacheMirror {
		p, ok := strings.CutPrefix(u.RawQuery, "path=")
		if !ok || !formulaMirrorPath.MatchString(p) || path.Clean(p) != p || strings.HasPrefix(p, "../") {
			return false
		}
		file = path.Base(p)
		if !strings.HasPrefix(file, formula+"-") {
			file = strings.TrimPrefix(file, "apache-")
		}
	} else if u.RawQuery != "" {
		return false
	} else {
		switch host {
		case "github.com", "static.crates.io", "registry.npmjs.org":
			return false
		case "files.pythonhosted.org":
			m := formulaSdist.FindStringSubmatch(u.Path)
			return m != nil && strings.ReplaceAll(m[1], "_", "-") == formula
		case "codeberg.org", "git.sr.ht":
			m := formulaForge.FindStringSubmatch(u.Path)
			return m != nil && strings.EqualFold(m[1], formula)
		}
	}
	suffix, ok := strings.CutPrefix(strings.ToLower(file), formula)
	if !ok {
		return false
	}
	m := formulaArtifact.FindStringSubmatch(suffix)
	if m == nil || (strings.HasPrefix(suffix, "-v") && len(m[1]) == 1) {
		return false
	}
	return m[2] != "-bin" || apacheMirror || strings.Contains(u.Path, "/"+m[1]+"/")
}

// Only consume literal tag and revision arguments on this URL declaration.
// Homebrew's separate formula revision is unrelated to the Git commit.
func formulaGitSource(dep *DependencyReference, suffix string, following []string) {
	if strings.ContainsAny(dep.Raw, "?#%") {
		return
	}
	u, err := url.Parse(dep.Raw)
	if err != nil || u.Scheme != "https" || u.Port() != "" {
		return
	}
	repo := formulaGitRepository.FindStringSubmatch(u.Path)
	if repo == nil || !formulaGitPath(repo[1]) {
		return
	}
	for i := 0; i < 2 && i < len(following) && strings.HasSuffix(suffix, ","); i++ {
		suffix += " " + strings.TrimSpace(following[i])
	}
	pin := formulaGitPin.FindStringSubmatch(suffix)
	if pin == nil || !formulaGitPath(pin[1]) {
		return
	}
	if strings.EqualFold(u.Host, "github.com") {
		if strings.Count(repo[1], "/") != 1 {
			return
		}
		dep.PackageType, dep.Name = "github", repo[1]
	} else {
		dep.PackageType = "generic"
		dep.Name = strings.ToLower(u.Host) + "/" + repo[1]
	}
	dep.OriginKind, dep.Version = OriginGit, pin[1]
	dep.Attributes["source_ref"] = pin[2]
	dep.Attributes["source_ref_kind"] = "revision"
}

func formulaGitPath(value string) bool {
	for part := range strings.SplitSeq(value, "/") {
		if part == "" || strings.HasPrefix(part, ".") || strings.Contains(part, "..") || strings.HasSuffix(part, ".") || strings.HasSuffix(part, ".lock") {
			return false
		}
	}
	return true
}
