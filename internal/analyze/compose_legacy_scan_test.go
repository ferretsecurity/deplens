package analyze

import "testing"

func TestScanLegacyComposeServices(t *testing.T) {
	result, err := Scan("../../testdata/docker/compose-legacy", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "docker-compose.dev.yml")
	if s.Detector != "docker-compose" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	db := dependencyByName(t, s.Dependencies, "postgres")
	if db.SourceGroup != "db.image" || db.Version != "16-alpine" || db.Scope != ScopeRuntime || db.Relationship != RelationshipDirect {
		t.Fatal(db)
	}
	cache := dependencyByName(t, s.Dependencies, "redis")
	if cache.SourceGroup != "cache.image" || cache.VersionConstraint != "7" || cache.Version != "" {
		t.Fatal(cache)
	}
}
