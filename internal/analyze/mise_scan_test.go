package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanMiseTools(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/mise", nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "mise.toml")
	if s.Detector != "mise-tools" || len(s.Dependencies) != 4 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "@example/cli")
	if d.PackageType != "npm" || d.Attributes["backend"] != "npm" || d.VersionConstraint != "1.2.3" || d.SourceGroup != "tools" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
	if dependencyByName(t, s.Dependencies, "example.org/tools/cmd/demo").PackageType != "golang" {
		t.Fatal(s)
	}
	tool := dependencyByName(t, s.Dependencies, "ruff")
	if tool.PackageType != "pypi" || tool.Attributes["backend"] != "pipx" || tool.VersionConstraint != "0.12.1" || tool.Raw != `pipx:ruff.version = "0.12.1"` {
		t.Fatal(tool)
	}
	root := t.TempDir()
	for _, file := range []string{".mise.toml", "othermise.toml", "mise.toml.bak"} {
		mustWriteFile(t, filepath.Join(root, file), "[tools]\nnode='22'")
	}
	result, err = Scan(root, nil, rules)
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	d = dependencyByName(t, sourceForPath(t, result, ".mise.toml").Dependencies, "node")
	if d.Name != "node" || d.PackageType != "generic" || d.VersionConstraint != "22" || d.Version != "" {
		t.Fatal(d)
	}
}
