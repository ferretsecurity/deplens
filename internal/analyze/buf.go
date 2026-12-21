package analyze

import (
	"fmt"
	"strings"

	"go.yaml.in/yaml/v4"
)

type bufManifestParserConfig struct{}

type bufManifestParser struct{}

type bufManifest struct {
	Version string      `yaml:"version"`
	Deps    []string    `yaml:"deps"`
	Modules []bufModule `yaml:"modules"`
}

type bufModule struct {
	Path string `yaml:"path"`
}

func newBufManifestParser(bufManifestParserConfig) (sourceAnalyzer, error) {
	return bufManifestParser{}, nil
}

func (bufManifestParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var manifest bufManifest
	if err := yaml.Unmarshal(content, &manifest); err != nil {
		return sourceAnalyzerResult{}, fmt.Errorf("parse Buf manifest %q: %w", path, err)
	}
	if manifest.Version == "" {
		return sourceAnalyzerResult{}, nil
	}

	dependencies := make([]DependencyReference, 0, len(manifest.Deps)+len(manifest.Modules))
	for _, raw := range manifest.Deps {
		name := strings.TrimSpace(raw)
		if name == "" {
			continue
		}
		moduleName, constraint := name, ""
		if separator := strings.LastIndex(name, ":"); separator > strings.LastIndex(name, "/") {
			moduleName, constraint = name[:separator], name[separator+1:]
		}
		dependencies = append(dependencies, DependencyReference{
			Raw:               name,
			Name:              moduleName,
			VersionConstraint: constraint,
			SourceGroup:       "deps",
			OriginKind:        OriginRegistry,
			Relationship:      RelationshipDirect,
			Scope:             ScopeRuntime,
		})
	}
	for _, module := range manifest.Modules {
		modulePath := strings.TrimSpace(module.Path)
		if modulePath == "" {
			continue
		}
		dependencies = append(dependencies, DependencyReference{
			Raw:          modulePath,
			Name:         modulePath,
			SourceGroup:  "modules",
			OriginKind:   OriginWorkspace,
			Relationship: RelationshipInconclusive,
		})
	}
	sortDependencyReferences(dependencies)

	result := sourceAnalyzerResult{
		Dependencies: dependencies,
		Analysis:     completeAnalysis(dependencies),
		Recognized:   true,
	}
	if manifest.Version != "v1beta1" && manifest.Version != "v1" && manifest.Version != "v2" {
		result.Analysis = identifiedAnalysis()
		if len(dependencies) > 0 {
			result.Analysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
		}
		result.Diagnostics = []Diagnostic{{
			Severity: DiagnosticWarning,
			Code:     "unsupported-manifest-version",
			Message:  fmt.Sprintf("Buf manifest version %s is unsupported. Dependency extraction may be incomplete.", manifest.Version),
		}}
	}
	return result, nil
}
