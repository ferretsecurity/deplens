package analyze

import (
	"encoding/json"
	"path/filepath"
	"strings"
)

type dotnetToolsParser struct{}

func newDotnetToolsParser(struct{}) (sourceAnalyzer, error) { return dotnetToolsParser{}, nil }

func (dotnetToolsParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var doc map[string]any
	err := json.Unmarshal(content, &doc)
	tools, hasTools := doc["tools"].(map[string]any)
	_, hasRoot := doc["isRoot"].(bool)
	if err != nil || doc["version"] != float64(1) || !hasRoot || !hasTools {
		// Keep path-based recognition for existing manifests with unsupported schemas.
		if filepath.Base(filepath.Dir(path)) == ".config" {
			return sourceAnalyzerResult{Recognized: true, Analysis: identifiedAnalysis()}, nil
		}
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var warnings []string
	for name, item := range tools {
		tool, _ := item.(map[string]any)
		version, _ := tool["version"].(string)
		if !nugetPackageName.MatchString(name) || !dotnetThreePartVersion.MatchString(version) || !validToolCommands(tool["commands"]) {
			warnings = append(warnings, "unresolved .NET tool declaration")
			continue
		}
		deps = append(deps, DependencyReference{
			Raw: name + "@" + version, Name: name, PackageType: "nuget", SourceGroup: "tools",
			VersionConstraint: version, OriginKind: OriginRegistry, Scope: ScopeDevelopment, Relationship: RelationshipDirect,
		})
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, warnings), nil
}

func validToolCommands(value any) bool {
	commands, ok := value.([]any)
	if !ok || len(commands) == 0 {
		return false
	}
	for _, command := range commands {
		name, _ := command.(string)
		if strings.TrimSpace(name) == "" {
			return false
		}
	}
	return true
}
