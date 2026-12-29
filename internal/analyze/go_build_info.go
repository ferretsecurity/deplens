package analyze

import (
	"bytes"
	"debug/buildinfo"
	"go/version"
	"strings"
)

type goBuildInfoParser struct{}

func newGoBuildInfoParser(struct{}) (sourceAnalyzer, error) { return goBuildInfoParser{}, nil }

func (goBuildInfoParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	var info *buildinfo.BuildInfo
	var err error
	if content == nil {
		info, err = buildinfo.ReadFile(path)
	} else {
		info, err = buildinfo.Read(bytes.NewReader(content))
	}
	// The filename alone gives no evidence that this is a Go binary.
	if err != nil || (len(info.Deps) == 0 && !version.IsValid(info.GoVersion)) {
		return sourceAnalyzerResult{}, nil
	}
	return goBuildDependencies(info), nil
}

func goBuildDependencies(info *buildinfo.BuildInfo) sourceAnalyzerResult {
	deps := make([]DependencyReference, 0, len(info.Deps)+1)
	if version.IsValid(info.GoVersion) {
		deps = append(deps, DependencyReference{
			Name: "stdlib", Raw: info.GoVersion, Version: strings.TrimPrefix(info.GoVersion, "go"),
			SourceGroup: "GoVersion", Scope: ScopeRuntime, Relationship: RelationshipInconclusive,
		})
	}
	for _, mod := range info.Deps {
		dep := DependencyReference{
			Name: mod.Path, Raw: mod.Path, Version: mod.Version,
			SourceGroup: "deps", Relationship: RelationshipInconclusive,
		}
		if repl := mod.Replace; repl != nil {
			if repl.Version == "" || repl.Version == "(devel)" {
				dep.Attributes = map[string]string{"replacement_path": repl.Path}
			} else {
				dep.Attributes = map[string]string{"replacement_name": repl.Path, "replacement_version": repl.Version}
			}
		}
		deps = append(deps, dep)
	}
	sortDependencyReferences(deps)
	return semanticAnalyzerResult(deps, nil)
}
