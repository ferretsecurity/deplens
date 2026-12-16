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

func TestScanSBTVersionValues(t *testing.T) {
	result, err := Scan("../../testdata/scala/sbt-versions", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path, name, raw, version, group string
		scope                           DependencyScope
	}{
		{"build.sbt", "example:client", "example%%client@1.7.0", "[1.7.0]", "libraryDependencies", ScopeRuntime},
		{"build.sbt", "example:client-tests", "example%%client-tests@1.7.0", "[1.7.0]", "libraryDependencies", ScopeTest},
		{"project/Dependencies.scala", "example:codec", "example%codec@2.3.1", "[2.3.1]", "libraryDependencies", ScopeRuntime},
		{"project/plugins.sbt", "example:sbt-tool", "example%sbt-tool@3.2.1", "[3.2.1]", "addSbtPlugin", ScopeBuild},
	} {
		s := sourceForPath(t, result, tc.path)
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.Raw != tc.raw || d.Scope != tc.scope || d.VersionConstraint != tc.version || d.SourceGroup != tc.group {
			t.Errorf("%s: %+v", tc.path, d)
		}
	}
}

func TestScanSBTSystemProperties(t *testing.T) {
	got, err := Scan("../../testdata/sbt-properties", nil, mustLoadDefaultRules(t))
	if err != nil || len(got.Sources) != 2 {
		t.Fatal(got, err)
	}
	src := sourceForPath(t, got, "project/BuildPlugin.scala")
	if src.Detector != "scala-sbt-auto-plugin" || src.Analysis.Extraction != ExtractionUnsupported || len(src.Dependencies) != 0 {
		t.Fatal(src)
	}
	plugins := sourceForPath(t, got, "project/plugins.sbt")
	if len(plugins.Dependencies) != 2 {
		t.Fatal(plugins)
	}
	d := dependencyByName(t, plugins.Dependencies, "org.example:sbt-tool")
	if d.Scope != ScopeBuild || d.PackageType != "maven" || d.SourceGroup != "addSbtPlugin" || d.VersionConstraint != "" || d.VERS != "" || d.Raw != `addSbtPlugin("org.example" % "sbt-tool" % sys.props("tool.version"))` {
		t.Fatal(d)
	}
}

func TestScanSBTSymbolicVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "scala", "sbt-symbolic"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "build.sbt")
	if len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	for _, tc := range []struct {
		name, raw string
		scope     DependencyScope
	}{
		{"sample:client", `"sample" %% "client" % Versions.client`, ScopeRuntime},
		{"sample:checks", `"sample" % "checks" % checksVersion.value % Test`, ScopeTest},
	} {
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.Raw != tc.raw || d.Scope != tc.scope || d.VersionConstraint != "" || d.VERS != "" || d.Version != "" || d.PackageType != "maven" {
			t.Fatal(d)
		}
	}
}
