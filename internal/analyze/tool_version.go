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
