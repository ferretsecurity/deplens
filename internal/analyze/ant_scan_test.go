package analyze

import "testing"

func TestAntMavenScan(t *testing.T) {
	result, err := Scan("../../testdata/ant-maven", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "build.xml")
	if s.Detector != "java-ant-build" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	codec := dependencyByName(t, s.Dependencies, "org.example:codec")
	if codec.PackageType != "maven" || codec.SourceGroup != "dependencyManagement" || codec.VersionConstraint != "[2.4.0]" || codec.Relationship != RelationshipInconclusive || codec.Raw != "org.example:codec:${codec.version}" {
		t.Fatal(codec)
	}
	tests := dependencyByName(t, s.Dependencies, "org.example:helpers")
	if tests.SourceGroup != "dependencies" || tests.Scope != ScopeTest || tests.Relationship != RelationshipDirect || tests.Attributes["classifier"] != "tests" || tests.VersionConstraint != "[3.1]" {
		t.Fatal(tests)
	}
}
