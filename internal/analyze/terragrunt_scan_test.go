package analyze

import "testing"

func TestScanTerragrunt(t *testing.T) {
	result, err := Scan("../../testdata/terragrunt", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"local", "registry"} {
		src := sourceForPath(t, result, dir+"/terragrunt.hcl")
		if src.Detector != "terragrunt" || len(src.Dependencies) != 1 || src.Analysis.Extraction != ExtractionComplete {
			t.Fatal(src)
		}
		dep := src.Dependencies[0]
		if dep.PackageType != "generic" || dep.SourceGroup != "terraform.source" || dep.Relationship != RelationshipDirect || dep.Scope != ScopeRuntime {
			t.Fatal(dep)
		}
		if dir == "local" {
			if dep.OriginKind != OriginPath || dep.Name != "" || dep.Attributes["source_path"] != "..//modules/example" {
				t.Fatal(dep)
			}
		} else if dep.OriginKind != OriginRegistry || dep.Name != "acme/network/aws" || dep.VersionConstraint != "1.2.3" || dep.Attributes["source_path"] != "modules/vpc" {
			t.Fatal(dep)
		}
	}
}
