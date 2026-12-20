package analyze

import "testing"

func TestScanComposeDefaultImages(t *testing.T) {
	t.Setenv("DB_IMAGE", "postgres:16")
	result, err := Scan("../../testdata/compose-defaults", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "compose.yaml")
	if s.Analysis.Extraction != ExtractionPartial || len(s.Dependencies) != 3 || len(s.Diagnostics) != 2 {
		t.Fatal(s)
	}
	db := dependencyByName(t, s.Dependencies, "redis")
	if db.Raw != "${DB_IMAGE-redis:7}" || db.Attributes["default_operator"] != "-" || db.SourceGroup != "services.db.image" || db.VersionConstraint != "7" || db.Version != "" {
		t.Fatal(db)
	}
	api := dependencyByName(t, s.Dependencies, "registry.example:5000/org/api")
	const digest = "sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
	if api.Attributes["digest"] != digest || api.Attributes["default_image"] != "registry.example:5000/org/api:2.1@"+digest || api.Version != "" || api.VersionConstraint != "2.1" || api.Relationship != RelationshipInconclusive {
		t.Fatal(api)
	}
	worker := dependencyByName(t, s.Dependencies, "alpine")
	if worker.Relationship != RelationshipDirect || worker.Version != "3.20" {
		t.Fatal(worker)
	}
}
