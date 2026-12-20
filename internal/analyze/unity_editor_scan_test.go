package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanUnityEditor(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/unity", nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "ProjectSettings/ProjectVersion.txt")
	if s.Detector != "unity-editor" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "unity-editor")
	if d.Raw != "2022.3.11f1" || d.VersionConstraint != d.Raw || d.Attributes["revision"] != "d00248457e15" || d.SourceGroup != "m_EditorVersion" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	root := t.TempDir()
	for _, p := range []string{"ProjectVersion.txt", "game/ProjectSettings/ProjectVersion.txt", "game/ProjectSettings/Other.txt"} {
		mustWriteFile(t, filepath.Join(root, p), "m_EditorVersion: 2018.3.0f2")
	}
	got, err := Scan(root, nil, rules)
	if err != nil || len(got.Sources) != 1 || got.Sources[0].Path != "game/ProjectSettings/ProjectVersion.txt" {
		t.Fatal(got, err)
	}
}
