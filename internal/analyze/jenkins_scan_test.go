package analyze

import "testing"

func TestScanJenkinsPlugins(t *testing.T) {
	result, err := Scan("../../testdata/jenkins", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	for _, name := range []string{"plugins.txt", "plugins.yaml"} {
		s := sourceForPath(t, result, name)
		if s.Detector != "jenkins-plugins" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, "git")
		if d.VersionConstraint != map[string]string{"plugins.txt": "latest", "plugins.yaml": "2.10"}[name] || d.PackageType != "generic" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect || d.SourceGroup != "plugins" {
			t.Fatal(d)
		}
	}
}
