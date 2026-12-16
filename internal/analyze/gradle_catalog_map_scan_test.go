package analyze

import "testing"

func TestScanGradleExtraMaps(t *testing.T) {
	result, err := Scan("../../testdata/gradle-extra", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "dependencies.gradle")
	if s.Detector != "java-gradle-script" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.example:api")
	if d.Raw != "org.example:api:$versions.api" || d.SourceGroup != "ext.androidLibrary" || d.Attributes["alias"] != "api" || d.PackageType != "maven" || d.VersionConstraint != "" {
		t.Fatal(d)
	}
}

func TestScanGradleMapVersions(t *testing.T) {
	result, err := Scan("../../testdata/gradle-map-versions", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	if d := dependencyByName(t, result.Sources[0].Dependencies, "org.example:optional"); d.VersionConstraint != "" {
		t.Fatal(d)
	}
	d := dependencyByName(t, result.Sources[0].Dependencies, "org.example:client")
	if d.VersionConstraint != "[2.4.0]" || d.Version != "" || d.Raw != "org.example:client:$versions.api" || d.Attributes["alias"] != "client" {
		t.Fatal(d)
	}
}
