package analyze

import (
	"fmt"
	"strings"

	"github.com/BurntSushi/toml"
	"golang.org/x/mod/semver"
)

type poetryLockParser struct{}

type poetryLockFile struct {
	Metadata *poetryLockMetadata `toml:"metadata"`
	Packages []poetryLockPackage `toml:"package"`
}

type poetryLockMetadata struct {
	LockVersion    string `toml:"lock-version"`
	PythonVersions string `toml:"python-versions"`
	ContentHash    string `toml:"content-hash"`
}

type poetryLockPackage struct {
	Name    string            `toml:"name"`
	Version string            `toml:"version"`
	Source  *poetryLockSource `toml:"source"`
}

type poetryLockSource struct {
	Type              string `toml:"type"`
	URL               string `toml:"url"`
	Reference         string `toml:"reference"`
	ResolvedReference string `toml:"resolved_reference"`
}

type poetryLockGitKey struct {
	name              string
	version           string
	url               string
	reference         string
	resolvedReference string
}

func newPoetryLockParser(raw poetryLockMatcherConfig) (sourceAnalyzer, error) {
	return poetryLockParser{}, nil
}

func (p poetryLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file poetryLockFile
	if err := toml.Unmarshal(content, &file); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse toml file %q: %w", path, err)
	}

	if len(file.Packages) == 0 && !hasPoetryLockMetadata(file.Metadata) {
		return sourceAnalyzerResult{}, nil
	}

	var incomplete []string
	dependencies := make([]DependencyReference, 0, len(file.Packages))
	seen := make(map[string]struct{}, len(file.Packages))
	seenGit := make(map[poetryLockGitKey]struct{})
	for i, pkg := range file.Packages {
		if shouldIgnorePoetryLockPackage(pkg) {
			continue
		}
		if pkg.Name == "" {
			incomplete = append(incomplete, fmt.Sprintf("package[%d]: expected a package name", i))
			continue
		}
		if pkg.Source != nil && strings.TrimSpace(pkg.Source.Type) == "git" {
			key := poetryLockGitKey{
				name:              pkg.Name,
				url:               strings.TrimSpace(pkg.Source.URL),
				reference:         strings.TrimSpace(pkg.Source.Reference),
				resolvedReference: strings.TrimSpace(pkg.Source.ResolvedReference),
			}
			if key.resolvedReference != "" {
				key.version = strings.TrimSpace(pkg.Version)
			}
			if _, ok := seenGit[key]; ok {
				continue
			}
			seenGit[key] = struct{}{}

			dep := DependencyReference{
				Raw:        pkg.Name,
				Name:       pkg.Name,
				Version:    key.version,
				OriginKind: OriginGit,
			}
			if key.url != "" {
				ensureDependencyAttribute(&dep, "source_url", key.url)
			}
			if key.resolvedReference != "" {
				ensureDependencyAttribute(&dep, "source_ref", key.resolvedReference)
				ensureDependencyAttribute(&dep, "source_ref_kind", "revision")
				if key.reference != "" {
					ensureDependencyAttribute(&dep, "source_requested_ref", key.reference)
				}
			} else if key.reference != "" {
				ensureDependencyAttribute(&dep, "source_ref", key.reference)
			}
			dependencies = append(dependencies, dep)
			continue
		}
		if pkg.Version == "" {
			incomplete = append(incomplete, fmt.Sprintf("package[%d]: expected a package version", i))
			continue
		}
		raw := pkg.Name + "==" + pkg.Version
		if _, ok := seen[raw]; ok {
			continue
		}
		seen[raw] = struct{}{}
		dependencies = append(dependencies, DependencyReference{
			Raw:     raw,
			Name:    pkg.Name,
			Version: pkg.Version,
		})
	}

	if len(dependencies) == 0 {
		dependencies = nil
	}
	if file.Metadata != nil {
		version := file.Metadata.LockVersion
		major := semver.Major("v" + version)
		if semver.IsValid("v"+version) && major != "v1" && major != "v2" {
			return withUnsupportedLockfileVersions(semanticAnalyzerResult(dependencies, nil), "Poetry", version), nil
		}
	}
	return semanticAnalyzerResult(dependencies, incomplete), nil
}

func hasPoetryLockMetadata(metadata *poetryLockMetadata) bool {
	if metadata == nil {
		return false
	}

	return metadata.LockVersion != "" || metadata.PythonVersions != "" || metadata.ContentHash != ""
}

func shouldIgnorePoetryLockPackage(pkg poetryLockPackage) bool {
	if pkg.Source == nil {
		return false
	}
	if strings.TrimSpace(pkg.Source.Type) == "directory" {
		return isSelfDirectorySource(pkg.Source.URL)
	}
	return false
}

func isSelfDirectorySource(value string) bool {
	switch strings.TrimSpace(value) {
	case ".", "./":
		return true
	default:
		return false
	}
}
