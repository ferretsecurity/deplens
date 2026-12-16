package analyze

import "testing"

func TestScanGradleBOM(t *testing.T) {
	result, err := Scan("../../testdata/java/gradle-bom", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "spring.gradle.kts")
	if s.Detector != "java-gradle-script" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 1 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.springframework.cloud:spring-cloud-dependencies")
	if d.SourceGroup != "dependencyManagement.imports.mavenBom" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.PackageType != "maven" || d.VersionConstraint != "[2025.1.0]" || d.VERS != "vers:maven/2025.1.0" {
		t.Fatal(d)
	}
}
