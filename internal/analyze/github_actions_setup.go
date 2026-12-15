package analyze

import (
	"fmt"
	"regexp"
	"strings"
	"time"

	"go.yaml.in/yaml/v4"
)

var githubSetupInputs = map[string]struct{ field, name string }{
	"dtolnay/rust-toolchain":                 {"toolchain", "rust"},
	"actions-rust-lang/setup-rust-toolchain": {"toolchain", "rust"},
	"moonrepo/setup-rust":                    {"channel", "rust"},

	"golangci/golangci-lint-action": {"version", "golangci-lint"},
	"docker/setup-buildx-action":    {"version", "buildx"},
	"goreleaser/goreleaser-action":  {"version", "goreleaser"},
	"azure/setup-helm":              {"version", "helm"},
	"gradle/actions/setup-gradle":   {"gradle-version", "gradle"},
	"subosito/flutter-action":       {"flutter-version", "flutter"},
	"actions/setup-node":            {"node-version", "node"},
	"actions/setup-go":              {"go-version", "go"},
	"actions/setup-python":          {"python-version", "python"},
	"actions/setup-java":            {"java-version", "java"},
	"actions/setup-dotnet":          {"dotnet-version", "dotnet"},
	"ruby/setup-ruby":               {"ruby-version", "ruby"},
	"pnpm/action-setup":             {"version", "pnpm"},
	"astral-sh/setup-uv":            {"version", "uv"},
	"oven-sh/setup-bun":             {"bun-version", "bun"},
}

var githubToolWildcard = regexp.MustCompile(`^[vV]?[0-9]+(?:\.[0-9]+)?\.[xX*]$`)

// Keep numeric comparisons as declared, without resolving the selected release.
const githubToolComparison = `(?:~>|[<>]=?|[=~^])[ \t]*[vV]?[0-9]+(?:\.[0-9]+){0,2}`

var githubToolRange = regexp.MustCompile(`^` + githubToolComparison + `(?:(?:[ \t]+|[ \t]*\|\|[ \t]*)` + githubToolComparison + `)*$`)

var githubNodeLTS = regexp.MustCompile(`^lts/(?:[A-Za-z]+|\*)$`)

func githubSetupChannel(tool, value string) bool {
	switch tool {
	case "node":
		return value == "latest" || value == "current" || value == "node" || githubNodeLTS.MatchString(value)
	case "go":
		return value == "stable" || value == "oldstable"
	case "bun":
		return value == "latest" || value == "canary"
	case "uv":
		return value == "latest" || value == "latest-known"
	case "rust":
		return githubRustChannel(value)
	default:
		return false
	}
}

func githubRustChannel(value string) bool {
	channel, date, dated := strings.Cut(value, "-")
	switch channel {
	case "stable", "beta", "nightly":
		if !dated {
			return true
		}
		_, err := time.Parse(time.DateOnly, date)
		return err == nil
	default:
		return false
	}
}

func appendGitHubSetupDependencies(deps []DependencyReference, action DependencyReference, step *yaml.Node, group string, index int) []DependencyReference {
	input, ok := githubSetupInputs[strings.ToLower(action.Name)]
	if !ok || action.OriginKind != OriginGit {
		return deps
	}
	node := githubYAMLField(step, "with", input.field)
	if node == nil || node.Kind != yaml.ScalarNode {
		return deps
	}
	// Read the original scalar so a Python version like 3.10 retains its last digit.
	value := strings.TrimSpace(node.Value)
	if strings.Contains(value, "\n") {
		switch input.name {
		case "java", "dotnet", "python":
		default:
			return deps
		}
	}
	inExpression := false
	for line := range strings.SplitSeq(value, "\n") {
		if inExpression || strings.Contains(line, "${{") {
			inExpression = !strings.Contains(line, "}}")
			continue
		}
		version := strings.TrimSpace(line)
		if !githubVersionLabel.MatchString(version) && !githubToolWildcard.MatchString(version) && !githubToolRange.MatchString(version) &&
			!githubSetupChannel(input.name, version) {
			continue
		}
		deps = append(deps, DependencyReference{
			PackageType: "generic", Raw: input.name + "@" + version, Name: input.name,
			VersionConstraint: version, SourceGroup: fmt.Sprintf("%s[%d].with.%s", group, index, input.field),
			Relationship: RelationshipDirect, Scope: ScopeBuild,
		})
	}
	return deps
}
