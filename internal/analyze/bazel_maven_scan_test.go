package analyze

import "testing"

func TestScanBazelMaven(t *testing.T) {
	result, err := Scan("../../testdata/bazel/maven", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"WORKSPACE", "jvm.bzl"} {
		s := sourceForPath(t, result, path)
		if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, "org.example:core")
		if d.VersionConstraint != "[1.0]" || d.Version != "" || d.SourceGroup != "maven_install" || d.PackageType != "maven" || d.OriginKind != OriginRegistry || d.Scope != ScopeBuild {
			t.Fatal(d)
		}
		if path == "WORKSPACE" {
			ui := dependencyByName(t, s.Dependencies, "org.example:ui")
			if ui.Attributes["type"] != "aar" || ui.VersionConstraint != "[2.0]" {
				t.Fatal(ui)
			}
		} else {
			dependencyByName(t, s.Dependencies, "example/demo")
			if d.Attributes["classifier"] != "tests" || d.Attributes["type"] != "jar" {
				t.Fatal(d)
			}
		}
	}
}

func TestScanBazelModuleMaven(t *testing.T) {
	result, err := Scan("../../testdata/bazel/maven", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "MODULE.bazel")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 3 {
		t.Fatal(s)
	}
	d := dependencyByName(t, s.Dependencies, "org.example:ui")
	if d.SourceGroup != "maven.install" || d.Name != "org.example:ui" || d.PackageType != "maven" || d.Attributes["classifier"] != "tests" || d.VersionConstraint != "[2.0]" || d.Scope != ScopeDevelopment {
		t.Fatal(d)
	}
}
