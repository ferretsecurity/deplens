package analyze

import (
	"regexp"
	"strings"
	"time"

	"github.com/BurntSushi/toml"
)

var rustRelease = regexp.MustCompile(`^1\.[0-9]+(?:\.[0-9]+)?$`)

func rustChannel(value string) bool {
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

func rustToolchain(file string, content []byte) (sourceAnalyzerResult, error) {
	// Only the extensionless file supports a single plain-text selector.
	channel := strings.TrimSpace(string(content))
	if file == "rust-toolchain.toml" || !(rustRelease.MatchString(channel) || rustChannel(channel)) {
		var config map[string]any
		if err := toml.Unmarshal(content, &config); err != nil {
			return sourceAnalyzerResult{}, nil
		}
		table, _ := config["toolchain"].(map[string]any)
		if _, hasPath := table["path"]; hasPath {
			return sourceAnalyzerResult{}, nil
		}
		channel, _ = table["channel"].(string)
		if !rustRelease.MatchString(channel) && !rustChannel(channel) {
			return sourceAnalyzerResult{}, nil
		}
	}
	dep := DependencyReference{
		Name: "rust", Raw: channel, VersionConstraint: channel, PackageType: "generic",
		SourceGroup: file, Scope: ScopeBuild, Relationship: RelationshipDirect,
	}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
