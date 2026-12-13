package analyze

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestScanDotnetDepsJSON(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "dotnet", "deps-json")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan: %v", err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("sources = %+v, want one", result.Sources)
	}
	source := sourceForPath(t, result, "Example.App.deps.json")
	if source.Detector != "dotnet-deps-json" || source.Form != FormManifest || !slices.Equal(source.Roles, []SourceRole{RoleResolution, RoleInventory}) {
		t.Fatalf("source = %+v", source)
	}
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("analysis = %+v", source.Analysis)
	}
	if !slices.Equal(source.Projects, []ProjectIdentity{{Name: "Example.App", Version: "1.0.0", Kind: "project"}}) {
		t.Fatalf("unexpected projects: %+v", source.Projects)
	}
	want := []DependencyReference{
		{PackageType: "nuget", Raw: "Example.Native/1.2.3.4", Name: "Example.Native", Version: "1.2.3.4", SourceGroup: "libraries"},
		{PackageType: "nuget", Raw: "Example.Runtime/2.5.0-rc.2", Name: "Example.Runtime", Version: "2.5.0-rc.2", SourceGroup: "libraries"},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("dependencies = %+v, want %+v", source.Dependencies, want)
	}
}
