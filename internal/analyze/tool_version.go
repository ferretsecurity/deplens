package analyze

import (
	"path/filepath"
	"regexp"
	"strings"
)

type toolVersionParser struct{}

func newToolVersionParser(struct{}) (sourceAnalyzer, error) { return toolVersionParser{}, nil }

var numericToolVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`)

func (toolVersionParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	file := filepath.Base(path)
	var name string
	switch file {
	case ".python-version":
		return pythonVersionFile(content), nil
	case "rust-toolchain", "rust-toolchain.toml":
		return rustToolchain(file, content)
	case ".nvmrc", ".node-version":
		name = "node"
	case ".ruby-version":
		name = "ruby"
	case ".bun-version":
		name = "bun"
	case ".terraform-version":
		name = "hashicorp/terraform"
	case ".bazelversion":
		name = "bazelbuild/bazel"
	default:
		return sourceAnalyzerResult{}, nil
	}
	// A version file selects a single toolchain. Never choose between competing lines.
	var raw string
	for line := range strings.SplitSeq(string(content), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		if raw != "" {
			return sourceAnalyzerResult{}, nil
		}
		raw = line
	}
	version := strings.TrimPrefix(raw, "v")
	if name == "ruby" {
		version = strings.TrimPrefix(raw, "ruby-")
	}
	if !numericToolVersion.MatchString(version) {
		return sourceAnalyzerResult{}, nil
	}
	dep := DependencyReference{
		Name: name, PackageType: "generic", Raw: raw, VersionConstraint: version,
		SourceGroup: file, Scope: ScopeBuild, Relationship: RelationshipDirect,
	}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}

// pyenv can select multiple interpreters in a single file.
var pythonVersionSelector = regexp.MustCompile(`^(?:[23]\.\d+(?:\.\d+)?|3\.(?:1[3-9]|[2-9]\d)(?:\.\d+)?t)$`)

func pythonVersionFile(content []byte) sourceAnalyzerResult {
	var deps []DependencyReference
	var incomplete []string
	for line := range strings.SplitSeq(string(content), "\n") {
		selector := strings.TrimSpace(line)
		if selector == "" || strings.HasPrefix(selector, "#") {
			continue
		}
		if !pythonVersionSelector.MatchString(selector) {
			if len(incomplete) == 0 {
				incomplete = append(incomplete, "unsupported Python interpreter selector")
			}
			continue
		}
		deps = append(deps, DependencyReference{
			Name: "python", Raw: selector, PackageType: "generic", VersionConstraint: selector,
			SourceGroup: ".python-version", Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}
	if len(deps) == 0 {
		return sourceAnalyzerResult{}
	}
	return semanticAnalyzerResult(deps, incomplete)
}
