package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanSBTProject(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "scala", "sbt-project"), nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 3 {
		t.Fatalf("scan %+v %v", result, err)
	}
	for _, tc := range []struct {
		path, name, kind, version, constraint string
		scope                                 DependencyScope
	}{
		{"plugins.sbt", "sample.build:sbt-example", "maven", "", "[2.0.0]", ScopeBuild},
		{"Dependencies.scala", "sample.xml:codec", "maven", "", "[2.1.0]", ScopeRuntime},
		{"build.properties", "sbt", "generic", "1.10.7", "", ScopeBuild},
	} {
		s := sourceForPath(t, result, "project/"+tc.path)
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.PackageType != PackageType(tc.kind) || d.Scope != tc.scope || d.Version != tc.version || d.VersionConstraint != tc.constraint {
			t.Fatalf("%s: %+v", tc.path, d)
		}
	}
}

func TestScanSBTScalaVersion(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "scala", "sbt-scala-version"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "build.sbt")
	if len(s.Dependencies) != 2 {
		t.Fatalf("%+v", s)
	}
	for _, d := range s.Dependencies {
		if d.SourceGroup == "scalaVersion" && d.Name == "org.scala-lang:scala-library" && d.Raw == `ThisBuild / scalaVersion := "2.13.16"` && d.PackageType == "maven" && d.VersionConstraint == "[2.13.16]" && d.Scope == ScopeRuntime && d.Relationship == RelationshipInconclusive {
			return
		}
	}
	t.Fatalf("missing Scala library in %+v", s)
}
