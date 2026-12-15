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
