package analyze

import "testing"

func TestScanKotlinPropertyVersions(t *testing.T) {
	result, err := Scan("../../testdata/gradle-kotlin-property", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "build.gradle.kts")
	if s.Analysis.Extraction != ExtractionPartial || len(s.Dependencies) != 3 {
		t.Fatal(s)
	}
	for _, name := range []string{"org.example:bom", "org.example:codec"} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.VersionConstraint != "[2.3.1]" || d.Version != "" || d.Raw != name+`:${project.ext["codec.version"]}` || d.PackageType != "maven" {
			t.Fatal(d)
		}
		if name == "org.example:codec" && (d.SourceGroup != "constraints.implementation" || d.Relationship != RelationshipInconclusive) {
			t.Fatal(d)
		}
	}
	d := dependencyByName(t, s.Dependencies, "org.example:api")
	if d.Raw != `org.example:api:${property("apiVersion")}` || d.VersionConstraint != "" || d.SourceGroup != "compileOnly" {
		t.Fatal(d)
	}
}
