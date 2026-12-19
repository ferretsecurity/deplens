package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanPNPMWorkspaceOverrides(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-overrides"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "pnpm-workspace.yaml")
	if s.Detector != "js-pnpm-workspace" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 3 {
		t.Fatalf("%+v", s)
	}
	lib := dependencyByName(t, s.Dependencies, "@scope/lib")
	if lib.PackageType != "npm" || lib.Attributes["selector"] != "parent@2>@scope/lib" || lib.SourceGroup != "overrides" {
		t.Fatalf("%+v", lib)
	}
	widget := dependencyByName(t, s.Dependencies, "@demo/widget")
	if widget.Attributes["selector"] != "@demo/widget@" || widget.VersionConstraint != "2.3.4" || widget.Relationship != RelationshipInconclusive {
		t.Fatalf("%+v", widget)
	}
	alias := dependencyByName(t, s.Dependencies, "replacement")
	if alias.Attributes["declared_name"] != "helper" || alias.VersionConstraint != "1.2.3" {
		t.Fatalf("%+v", alias)
	}
}

func TestPNPMWorkspaceFilenamesWithoutOverrides(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, name := range []string{"pnpm-workspace.yaml", "pnpm-workspace.yml"} {
		path := filepath.Join(t.TempDir(), name)
		mustWriteFile(t, path, "packages: ['packages/*']\n")
		source, found, err := rules.AnalyzeDependencySource(path, name)
		if err != nil || !found || source.Detector != "js-pnpm-workspace" || source.Analysis != identifiedAnalysis() {
			t.Fatalf("%s: %+v %v", name, source, err)
		}
	}
}
