package analyze

import "testing"

func TestScanGradleUnresolvedPluginVersions(t *testing.T) {
	result, err := Scan("../../testdata/gradle-plugin-expressions", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ file, name, expr string }{
		{"settings.gradle", "org.example.tool", "${toolVersion}"},
		{"settings.gradle", "org.example.extra", "$extraVersion"},
		{"build.gradle.kts", "org.jetbrains.kotlin.jvm", "{{plugin_version}}"},
	} {
		s := sourceForPath(t, result, tc.file)
		if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.VersionConstraint != "" || d.Version != "" || d.VERS != "" || d.Raw != tc.name+":"+tc.expr || d.SourceGroup != "plugins" || d.Scope != ScopeBuild || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
	s := sourceForPath(t, result, "build.gradle.kts")
	if d := dependencyByName(t, s.Dependencies, "org.example.fixed"); d.VersionConstraint != "2.0" {
		t.Fatal(d)
	}
}
