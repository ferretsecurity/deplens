package analyze

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
)

type composerLockParser struct{}

type composerLockFile struct {
	Packages    []composerLockPackage `json:"packages"`
	PackagesDev []composerLockPackage `json:"packages-dev"`
}

type composerLockPackage struct {
	Name    string `json:"name"`
	Version string `json:"version"`
	Type    string `json:"type"`
}

func newComposerLockParser(raw composerLockMatcherConfig) (sourceAnalyzer, error) {
	return composerLockParser{}, nil
}

func (p composerLockParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var file composerLockFile
	if err := json.Unmarshal(content, &file); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse json file %q: %w", path, err)
	}

	if file.Packages == nil && file.PackagesDev == nil {
		return sourceAnalyzerResult{}, nil
	}

	groups := []composerLockDependencyGroup{
		{Name: "packages", Packages: file.Packages},
		{Name: "packages-dev", Packages: file.PackagesDev},
	}
	var values []DependencyReference
	var incomplete []string
	for _, group := range groups {
		seen := make(map[string]struct{})
		for i, pkg := range group.Packages {
			if strings.TrimSpace(pkg.Name) == "" {
				incomplete = append(incomplete, fmt.Sprintf("%s[%d]: missing package name", group.Name, i))
				continue
			}

			raw := pkg.Name
			if pkg.Version != "" {
				raw += "@" + pkg.Version
			}
			if _, ok := seen[raw]; ok {
				continue
			}
			seen[raw] = struct{}{}
			dep := DependencyReference{
				Raw:         raw,
				Name:        pkg.Name,
				Version:     pkg.Version,
				SourceGroup: group.Name,
			}
			if pkg.Type != "" {
				dep.Attributes = map[string]string{"package_type": pkg.Type}
			}
			values = append(values, dep)
		}
	}

	slices.SortFunc(values, func(a, b DependencyReference) int {
		if a.SourceGroup == b.SourceGroup {
			switch {
			case a.Raw < b.Raw:
				return -1
			case a.Raw > b.Raw:
				return 1
			default:
				return 0
			}
		}
		if a.SourceGroup < b.SourceGroup {
			return -1
		}
		return 1
	})
	return semanticAnalyzerResult(values, incomplete), nil
}

type composerLockDependencyGroup struct {
	Name     string
	Packages []composerLockPackage
}
