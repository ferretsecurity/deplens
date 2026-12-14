package analyze

import (
	"fmt"
	"go/version"
	"strings"

	"golang.org/x/mod/modfile"
	"golang.org/x/mod/module"
)

type goModMatcherConfig struct{}

type goModMatcher struct{}

func newGoModMatcher(raw goModMatcherConfig) (sourceAnalyzer, error) {
	return goModMatcher{}, nil
}

func (m goModMatcher) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	parsed, err := modfile.Parse(path, content, nil)
	if err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse go.mod file %q: %w", path, err)
	}

	replacements := indexGoReplacements(parsed.Replace)
	dependencies := make([]DependencyReference, 0, len(parsed.Require))
	for _, req := range parsed.Require {
		dep := DependencyReference{
			Raw:     req.Mod.Path,
			Name:    req.Mod.Path,
			Version: req.Mod.Version,
		}
		if target, ok := replacements.target(req.Mod); ok {
			if target.Version == "" {
				dep.Attributes = map[string]string{"replacement_path": target.Path}
			} else {
				dep.Attributes = map[string]string{"replacement_name": target.Path, "replacement_version": target.Version}
			}
		}
		if req.Indirect {
			dep.SourceGroup = "indirect"
		}
		dependencies = append(dependencies, dep)
	}

	if parsed.Go != nil {
		dependencies = append(dependencies, DependencyReference{
			PackageType: "generic", Name: "go", Raw: "go " + parsed.Go.Version,
			SourceGroup: "go", VersionConstraint: ">= " + parsed.Go.Version,
			Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}
	if tool := parsed.Toolchain; tool != nil && version.IsValid(tool.Name) {
		dependencies = append(dependencies, DependencyReference{
			PackageType: "generic", Name: "go", Raw: "toolchain " + tool.Name,
			SourceGroup: "toolchain", Version: strings.TrimPrefix(tool.Name, "go"),
			Scope: ScopeBuild, Relationship: RelationshipDirect,
		})
	}

	return sourceAnalyzerResult{
		Dependencies: dependencies,
		Analysis:     completeAnalysis(dependencies),
		Recognized:   true,
	}, nil
}

type goReplacements map[module.Version]module.Version

func indexGoReplacements(directives []*modfile.Replace) goReplacements {
	replacements := make(goReplacements, len(directives))
	for _, directive := range directives {
		replacements[directive.Old] = directive.New
	}
	return replacements
}

func (r goReplacements) target(required module.Version) (module.Version, bool) {
	if target, ok := r[required]; ok {
		return target, true
	}
	target, ok := r[module.Version{Path: required.Path}]
	return target, ok
}
