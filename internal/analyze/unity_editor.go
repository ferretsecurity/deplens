package analyze

import (
	"regexp"
	"strings"
)

type unityEditorParser struct{}

func newUnityEditorParser(struct{}) (sourceAnalyzer, error) { return unityEditorParser{}, nil }

var unityVersion = regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+[abfp][0-9]+(?:c[0-9]+)?$`)
var unityRevision = regexp.MustCompile(`^\(([0-9a-f]{12})\)$`)

func (unityEditorParser) Analyze(_ string, content []byte) (sourceAnalyzerResult, error) {
	var version, withRevision string
	for line := range strings.SplitSeq(strings.TrimPrefix(string(content), "\uFEFF"), "\n") {
		key, value, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		switch key {
		case "m_EditorVersion":
			if version != "" {
				return sourceAnalyzerResult{}, nil
			}
			version = strings.TrimSpace(value)
			if !unityVersion.MatchString(version) {
				return sourceAnalyzerResult{}, nil
			}
		case "m_EditorVersionWithRevision":
			withRevision = strings.TrimSpace(value)
		}
	}
	if version == "" {
		return sourceAnalyzerResult{}, nil
	}
	dep := DependencyReference{Name: "unity-editor", PackageType: "generic", Raw: version, VersionConstraint: version, SourceGroup: "m_EditorVersion", Scope: ScopeBuild, Relationship: RelationshipDirect}
	if suffix, ok := strings.CutPrefix(withRevision, version+" "); ok {
		if m := unityRevision.FindStringSubmatch(suffix); m != nil {
			dep.Attributes = map[string]string{"revision": m[1]}
		}
	}
	return semanticAnalyzerResult([]DependencyReference{dep}, nil), nil
}
