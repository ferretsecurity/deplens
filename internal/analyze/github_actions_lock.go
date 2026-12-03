package analyze

import (
	"fmt"
	"regexp"
	"strings"

	"go.yaml.in/yaml/v4"
)

type githubActionsLockParserConfig struct{}
type githubActionsLockParser struct{}

type githubActionsLockFile struct {
	Version      string    `yaml:"version"`
	Dependencies yaml.Node `yaml:"dependencies"`
}

type githubActionsLockEntry struct {
	Ref      string `yaml:"ref"`
	Commit   string `yaml:"commit"`
	Hostname string `yaml:"hostname"`
}

var githubActionsLockPin = regexp.MustCompile(`^[^/@:\s]+/[^/@:\s]+@[^:\s]+$`)
var githubActionsLockCommit = regexp.MustCompile(`^(sha1-[[:xdigit:]]{40}|sha256-[[:xdigit:]]{64})$`)
var githubActionsLockHostname = regexp.MustCompile(`^(github\.com|[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?\.ghe\.com)$`)

func newGithubActionsLockParser(githubActionsLockParserConfig) (sourceAnalyzer, error) {
	return githubActionsLockParser{}, nil
}

func (githubActionsLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var lock githubActionsLockFile
	if err := yaml.Unmarshal(content, &lock); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Actions lockfile %q: %w", path, err)
	}
	if lock.Version != "v0.0.2" && lock.Version != "v0.0.3" {
		message := fmt.Sprintf("unsupported GitHub Actions lockfile version %q (expected v0.0.2 or v0.0.3)", lock.Version)
		return sourceAnalyzerResult{
			Recognized:  true,
			Analysis:    identifiedAnalysis(),
			Diagnostics: diagnosticsFromMessages(DiagnosticWarning, incompleteExtractionCode, []string{message}),
		}, nil
	}
	var entries map[string]yaml.Node
	if lock.Dependencies.Kind != 0 {
		if lock.Dependencies.Kind != yaml.MappingNode {
			return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Actions lockfile %q: dependencies must be a mapping", path)
		}
		if err := lock.Dependencies.Decode(&entries); err != nil {
			return sourceAnalyzerResult{}, fmt.Errorf("parse GitHub Actions lockfile %q dependencies: %w", path, err)
		}
	}

	dependencies := make([]DependencyReference, 0, len(entries))
	var incomplete []string
	for _, raw := range sortedStringKeys(entries) {
		node := entries[raw]
		var entry githubActionsLockEntry
		if err := node.Decode(&entry); err != nil {
			incomplete = append(incomplete, fmt.Sprintf("dependencies.%s: %v", raw, err))
			continue
		}
		if lock.Version == "v0.0.2" {
			if entry.Hostname != "" {
				incomplete = append(incomplete, "dependencies."+raw+": hostname requires lockfile v0.0.3")
				continue
			}
			entry.Hostname = "github.com"
		}
		dependency, message := githubActionsLockDependency(raw, entry)
		if message != "" {
			incomplete = append(incomplete, "dependencies."+raw+": "+message)
			continue
		}
		dependencies = append(dependencies, dependency)
	}

	sortDependencyReferences(dependencies)
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func githubActionsLockDependency(raw string, entry githubActionsLockEntry) (DependencyReference, string) {
	if !githubActionsLockPin.MatchString(raw) || strings.HasPrefix(raw, "./") {
		return DependencyReference{}, "key must be an owner/repository@ref pin"
	}
	if strings.TrimSpace(entry.Ref) == "" {
		return DependencyReference{}, "ref is required"
	}
	if !githubActionsLockCommit.MatchString(entry.Commit) {
		return DependencyReference{}, "commit must be a sha1- or sha256-prefixed full commit hash"
	}
	_, commit, _ := strings.Cut(entry.Commit, "-")
	name, _, _ := strings.Cut(raw, "@")
	attributes := map[string]string{"source_ref": entry.Ref}
	if entry.Hostname != "" {
		if !githubActionsLockHostname.MatchString(entry.Hostname) {
			return DependencyReference{}, "hostname must be github.com or a lowercase GHE tenant hostname"
		}
		attributes["source_url"] = "https://" + entry.Hostname + "/" + name
	}
	return DependencyReference{
		Raw:         raw,
		Name:        name,
		Version:     commit,
		SourceGroup: "dependencies",
		OriginKind:  OriginGit,
		Scope:       ScopeRuntime,
		Attributes:  attributes,
	}, ""
}
