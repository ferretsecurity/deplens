package analyze

import "testing"

func TestScanGradleForcedVersions(t *testing.T) {
	result, err := Scan("../../testdata/gradle-force", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "build.gradle.kts")
	if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial {
		t.Fatal(s)
	}
	fixed := dependencyByName(t, s.Dependencies, "org.example:codec")
	if fixed.PackageType != "maven" || fixed.VersionConstraint != "[1.3]" || fixed.SourceGroup != "resolutionStrategy.force" {
		t.Fatal(fixed)
	}
	d := dependencyByName(t, s.Dependencies, "org.example:core")
	if d.Raw != "org.example:core:$coreVersion" || d.VersionConstraint != "" {
		t.Fatal(d)
	}
}
