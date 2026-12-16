package analyze

import (
	"path/filepath"
	"testing"
)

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

func TestScanRootProjectGradleCatalog(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "catalog.gradle"), `rootProject.ext.V = "2.1"
rootProject.ext.D = "3"
rootProject.ext.D = "4"
rootProject.ext.deps = [
 api: "org:api:$V",
 ambiguous: "org:other:$D",
]`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "catalog.gradle")
	d := dependencyByName(t, s.Dependencies, "org:api")
	if d.PackageType != "maven" || d.SourceGroup != "ext.deps" || d.VersionConstraint != "[2.1]" || d.VERS != "vers:maven/2.1" {
		t.Fatal(d)
	}
	if d := dependencyByName(t, s.Dependencies, "org:other"); d.VersionConstraint != "" {
		t.Fatal(d)
	}
}

func TestScanGradleIndexedVersions(t *testing.T) {
	result, err := Scan("../../testdata/gradle-indexed", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	d := dependencyByName(t, sourceForPath(t, result, "config.gradle").Dependencies, "org.example:ui")
	if d.VersionConstraint != "[1.2.3]" || d.SourceGroup != "ext.support" || d.Attributes["alias"] != "ui" || d.Raw != `org.example:ui:${versions["ui-core"]}` {
		t.Fatal(d)
	}
}

func TestScanGradleNestedCatalog(t *testing.T) {
	result, err := Scan("../../testdata/gradle-nested-catalog", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	deps := sourceForPath(t, result, "build.gradle").Dependencies
	if len(deps) != 3 {
		t.Fatal(deps)
	}
	api := dependencyByName(t, deps, "org.example:api")
	if api.Attributes["alias"] != "android.api" || api.VersionConstraint != "[1.2]" {
		t.Fatal(api)
	}
	tests := dependencyByName(t, deps, "org.example:test")
	if tests.Attributes["alias"] != "android.tests.0" || tests.Attributes["extension"] != "aar" || tests.VersionConstraint != "[2.3]" || tests.Raw != "org.example:test:2.3@aar" {
		t.Fatal(tests)
	}
	codec := dependencyByName(t, deps, "org.example:codec")
	if codec.VersionConstraint != "[3.4]" || codec.Raw != "'org.example:codec:' + codecVersion" || codec.Relationship != RelationshipInconclusive {
		t.Fatal(codec)
	}
}
