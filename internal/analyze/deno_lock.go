package analyze

import (
	"encoding/json"
	"fmt"
	"strings"
)

type denoLockParser struct{}

type denoLockPackages struct {
	JSR map[string]json.RawMessage `json:"jsr"`
	NPM map[string]json.RawMessage `json:"npm"`
}

type denoLockFile struct {
	Version  string                     `json:"version"`
	Remote   map[string]json.RawMessage `json:"remote"`
	Packages denoLockPackages           `json:"packages"`
	JSR      map[string]json.RawMessage `json:"jsr"`
	NPM      map[string]json.RawMessage `json:"npm"`
}

func newDenoLockParser(denoLockParserConfig) (sourceAnalyzer, error) {
	return denoLockParser{}, nil
}

func (denoLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var lock denoLockFile
	if err := json.Unmarshal(content, &lock); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Deno lockfile %q: %w", path, err)
	}
	if lock.Version == "" {
		return sourceAnalyzerResult{}, nil
	}

	dependencies := make([]DependencyReference, 0, len(lock.Remote)+len(lock.Packages.JSR)+len(lock.Packages.NPM)+len(lock.JSR)+len(lock.NPM))
	var incomplete []string
	seen := make(map[string]struct{})
	for _, key := range sortedRawMessageKeys(lock.Remote) {
		sourceURL := strings.TrimSpace(key)
		if sourceURL == "" {
			incomplete = append(incomplete, fmt.Sprintf("remote[%q]: expected a non-empty source URL", key))
			continue
		}
		dependencies = appendUniqueDependency(dependencies, seen, "remote\x00"+sourceURL, DependencyReference{
			Raw:          sourceURL,
			SourceGroup:  "remote",
			OriginKind:   OriginURL,
			Relationship: RelationshipInconclusive,
			Scope:        ScopeRuntime,
			Attributes:   map[string]string{"source_url": sourceURL},
		})
	}
	for _, group := range []struct {
		registry string
		packages map[string]json.RawMessage
	}{
		{"jsr", lock.Packages.JSR},
		{"npm", lock.Packages.NPM},
		{"jsr", lock.JSR},
		{"npm", lock.NPM},
	} {
		for _, packageKey := range sortedRawMessageKeys(group.packages) {
			name, version := splitDenoLockPackageKey(packageKey)
			if name == "" || version == "" {
				incomplete = append(incomplete, fmt.Sprintf("%s[%q]: expected a package name and version", group.registry, packageKey))
				continue
			}
			dependency := DependencyReference{
				Raw:          packageKey,
				Name:         name,
				Version:      version,
				SourceGroup:  group.registry,
				OriginKind:   OriginRegistry,
				Relationship: RelationshipInconclusive,
				Scope:        ScopeRuntime,
				Attributes:   map[string]string{"registry": group.registry},
			}
			if group.registry == "npm" {
				dependency.PackageType = "npm"
			}
			dependencies = appendUniqueDependency(dependencies, seen, group.registry+"\x00"+dependency.Raw, dependency)
		}
	}
	sortDependencyReferences(dependencies)

	if !isDenoLockVersion(lock.Version) {
		return withUnsupportedLockfileVersions(semanticAnalyzerResult(dependencies, nil), "Deno", lock.Version), nil
	}
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func isDenoLockVersion(version string) bool {
	switch version {
	case "1", "2", "3", "4", "5":
		return true
	default:
		return false
	}
}

func splitDenoLockPackageKey(value string) (name, version string) {
	value = strings.TrimSpace(value)
	// The first separator after a possible scope starts the package version.
	// npm peer identities follow the version, separated by underscores.
	start := 0
	if strings.HasPrefix(value, "@") {
		start = 1
	}
	index := strings.Index(value[start:], "@")
	if index <= 0 {
		return "", ""
	}
	index += start
	version, _, _ = strings.Cut(value[index+1:], "_")
	return value[:index], version
}
