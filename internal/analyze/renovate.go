package analyze

import (
	"encoding/json"
	"regexp"
	"strings"
)

type renovateParser struct{}

func newRenovateParser(struct{}) (sourceAnalyzer, error) { return renovateParser{}, nil }

var renovatePreset = regexp.MustCompile(`^(github|gitlab|local)>([a-zA-Z0-9_.-]+(?:/[a-zA-Z0-9_.-]+)+)(?::([a-zA-Z0-9_.-]+)|//([a-zA-Z0-9_./-]+))?(?:#([a-zA-Z0-9_./+-]+))?$`)

func (renovateParser) Analyze(path string, content []byte) (sourceAnalyzerResult, error) {
	data, err := normalizeJSONConfig(content, strings.HasSuffix(path, ".json5"))
	var config map[string]json.RawMessage
	var presets []any
	if err != nil || json.Unmarshal(data, &config) != nil || json.Unmarshal(config["extends"], &presets) != nil {
		return sourceAnalyzerResult{}, nil
	}
	var deps []DependencyReference
	var warnings []string
	for _, item := range presets {
		raw, ok := item.(string)
		if ok && !strings.Contains(raw, ">") {
			continue
		}
		d, valid := renovateDependency(raw)
		if !valid {
			if len(warnings) == 0 {
				warnings = append(warnings, "unresolved Renovate repository preset")
			}
			continue
		}
		deps = append(deps, d)
	}
	if len(deps) == 0 && len(warnings) == 0 {
		return sourceAnalyzerResult{}, nil
	}
	return semanticAnalyzerResult(deps, warnings), nil
}

func renovateDependency(raw string) (DependencyReference, bool) {
	m := renovatePreset.FindStringSubmatch(raw)
	if m == nil || m[1] == "github" && strings.Count(m[2], "/") != 1 {
		return DependencyReference{}, false
	}
	for _, value := range m[2:] {
		if value == "" {
			continue
		}
		for segment := range strings.SplitSeq(value, "/") {
			if segment == "" || segment == "." || segment == ".." {
				return DependencyReference{}, false
			}
		}
	}
	attrs := map[string]string{"platform": m[1]}
	if m[3] != "" {
		attrs["preset"] = m[3]
	}
	if m[4] != "" {
		attrs["source_path"] = m[4]
	}
	if m[5] != "" {
		attrs["source_ref"] = m[5]
	}
	return DependencyReference{Raw: raw, Name: m[2], PackageType: "generic", SourceGroup: "extends", OriginKind: OriginGit, Scope: ScopeDevelopment, Relationship: RelationshipDirect, Attributes: attrs}, true
}
