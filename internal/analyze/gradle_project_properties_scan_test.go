package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanGradleProjectProperties(t *testing.T) {
	result, err := Scan("../../testdata/gradle-properties", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "gradle.properties")
	if s.Detector != "java-gradle-properties" || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	for _, name := range []string{"org.example:codec", "org.example:tests"} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.PackageType != "maven" || d.SourceGroup != "codecVersion" || d.VersionConstraint != "[2.4.0]" || d.VERS != "vers:maven/2.4.0" || d.Raw != "codecVersion = 2.4.0" || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
}

func TestScanGradlePropertyBoundaries(t *testing.T) {
	root := t.TempDir()
	const script = `dependencies {
 implementation "org:api:$v"
}`
	for _, dir := range []string{"nested", "override", "buildSrc", "ignored"} {
		mustWriteFile(t, filepath.Join(root, dir, "build.gradle"), script)
	}
	for _, file := range []string{"settings.gradle", "nested/settings.gradle.kts", "gradle.properties", "override/gradle.properties"} {
		mustWriteFile(t, filepath.Join(root, file), "v=1")
	}
	result, err := Scan(root, []string{"ignored"}, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range result.Sources {
		if s.Detector == "java-gradle-properties" {
			t.Fatal(s)
		}
	}
}

func TestScanGradleExplicitPropertyConsumers(t *testing.T) {
	result, err := Scan("../../testdata/gradle-consumers", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "gradle.properties")
	if len(s.Dependencies) != 6 {
		t.Fatal(s)
	}
	for name, version := range map[string]string{
		"org.example.tool:org.example.tool.gradle.plugin": "[2.1]",
		"org.example:codec":   "[3.0]",
		"org.example:managed": "[4.2]", "org.example:forced": "[4.2]", "org.example:shared": "[3.0]",
		"org.example:platform": "",
	} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.VersionConstraint != version || d.PackageType != "maven" || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
	}
}

func TestGradlePropertyInheritanceAcrossRemappedProject(t *testing.T) {
	result, err := Scan("../../testdata/gradle-property-inheritance", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "gradle.properties")
	if len(s.Dependencies) != 1 || s.Dependencies[0].Name != "org.example:codec" || s.Dependencies[0].VersionConstraint != "[2.4.0]" {
		t.Fatal(s)
	}
}
