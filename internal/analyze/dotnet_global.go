package analyze

import (
	"encoding/json"
	"regexp"
)

type dotnetGlobalParser struct{}

func newDotnetGlobalParser(struct{}) (sourceAnalyzer, error) { return dotnetGlobalParser{}, nil }

var dotnetThreePartVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+(?:-[a-zA-Z0-9-]+(?:\.[a-zA-Z0-9-]+)*)?$`)
var nugetPackageName = regexp.MustCompile(`^[a-zA-Z0-9_]+(?:[.-][a-zA-Z0-9_]+)*$`)

func (dotnetGlobalParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	data, err := normalizeJSONC(content)
	var doc map[string]any
	if err != nil || json.Unmarshal(data, &doc) != nil {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var warnings []string
	if sdk, ok := doc["sdk"].(map[string]any); ok {
		if value, exists := sdk["version"]; exists {
			version, _ := value.(string)
			if dotnetThreePartVersion.MatchString(version) {
				deps = append(deps, DependencyReference{Raw: "dotnet-sdk@" + version, Name: "dotnet-sdk", PackageType: "generic", SourceGroup: "sdk.version", VersionConstraint: version, Scope: ScopeBuild, Relationship: RelationshipDirect})
			} else {
				warnings = append(warnings, "unresolved .NET sdk.version")
			}
		}
	}
	if packages, ok := doc["msbuild-sdks"].(map[string]any); ok {
		for name, value := range packages {
			version, _ := value.(string)
			if !nugetPackageName.MatchString(name) || !dotnetThreePartVersion.MatchString(version) {
				warnings = append(warnings, "unresolved MSBuild SDK constraint")
				continue
			}
			deps = append(deps, DependencyReference{Raw: name + "@" + version, Name: name, PackageType: "nuget", SourceGroup: "msbuild-sdks", VersionConstraint: version, OriginKind: OriginRegistry, Scope: ScopeBuild, Relationship: RelationshipInconclusive})
		}
	}
	if len(deps) == 0 && len(warnings) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, warnings), nil
}
