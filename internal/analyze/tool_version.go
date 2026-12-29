package analyze

import (
	"path/filepath"
	"regexp"
	"strings"
)

type toolVersionParser struct{}

func newToolVersionParser(struct{}) (sourceAnalyzer, error) { return toolVersionParser{}, nil }

var numericToolVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+){0,2}$`)

var rubyPatchlevel = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+-p[0-9]+$`)
var rubyGemset = regexp.MustCompile(`^[A-Za-z0-9_][\w.-]*$`)
var bazelMajorSeries = regexp.MustCompile(`^[0-9]+\.x$`)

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
	valid := numericToolVersion.MatchString(version)
	switch name {
	case "ruby":
		selector, gemset, attached := strings.Cut(strings.TrimPrefix(raw, "ruby-"), "@")
		if attached && !rubyGemset.MatchString(gemset) {
			return sourceAnalyzerResult{}, nil
		}
		version = selector
		valid = numericToolVersion.MatchString(version) || rubyPatchlevel.MatchString(version) || githubJRuby.MatchString(version)
	case "node":
		valid = valid || nodeToolSelector(raw)
	case "bazelbuild/bazel":
		valid = valid || bazelMajorSeries.MatchString(raw)
	}
	if !valid {
		return sourceAnalyzerResult{}, nil
	}
	dep := DependencyReference{
		Name: name, PackageType: "generic", Raw: raw, VersionConstraint: version,
		SourceGroup: file, Scope: ScopeBuild, Relationship: RelationshipDirect,
	}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}

func nodeToolSelector(raw string) bool {
	return raw == "node" || raw == "stable" || githubNodeLTS.MatchString(raw) ||
		githubToolWildcard.MatchString(raw) || packageLockExactVersion(raw)
}
