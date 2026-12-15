package analyze

import "testing"

func TestScanBicep(t *testing.T) {
	result, err := Scan("../../testdata/bicep", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "main.bicep")
	if s.Detector != "azure-bicep" || len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "Microsoft.Storage/storageAccounts")
	if d.SourceGroup != "resource.account" || d.VersionConstraint != "2023-05-01" || d.Version != "" || d.Raw != "Microsoft.Storage/storageAccounts@2023-05-01" || d.PackageType != "generic" || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
}

func TestScanBicepExtensions(t *testing.T) {
	result, err := Scan("../../testdata/bicep", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "extensions.bicep")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	for name, version := range map[string]string{"Microsoft.Graph/applications": "v1.0", "Radius.Core/recipePacks": "2025-08-01-preview"} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.VersionConstraint != version || d.Raw != name+"@"+version || d.Version != "" {
			t.Fatal(d)
		}
	}
}
