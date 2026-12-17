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

func TestGradlePropertyReceivers(t *testing.T) {
	for _, tc := range []struct {
		name, file, script string
		want               bool
	}{
		{"project", "build.gradle", `dependencies {
 implementation "org.demo:codec:${project.codecVersion}"
}`, true},
		{"map", "build.gradle", `ext.deps = [
 codec: "org.demo:codec:$codecVersion",
]`, true},
		{"delegate", "build.gradle.kts", `val codecVersion by properties
dependencies {
 implementation("org.demo:codec:$codecVersion")
}`, true},
		{"shadowed project", "build.gradle", `def project = other
dependencies {
 implementation "org.demo:codec:${project.codecVersion}"
}`, false},
		{"other receiver", "build.gradle", `dependencies {
 implementation "org.demo:codec:${other.codecVersion}"
}`, false},
		{"shadowed map entry", "build.gradle", `def codecVersion = lookup()
ext.deps = [
 codec: "org.demo:codec:$codecVersion",
]`, false},
		{"unrelated map", "build.gradle", `ext.labels = [
 codec: "org.demo:codec:$codecVersion",
]`, false},
		{"local properties", "build.gradle.kts", `val properties = mapOf("codecVersion" to "9")
val codecVersion by properties
dependencies {
 implementation("org.demo:codec:$codecVersion")
}`, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "settings.gradle"), "")
			mustWriteFile(t, filepath.Join(root, "gradle.properties"), "codecVersion=2.1")
			mustWriteFile(t, filepath.Join(root, tc.file), tc.script)
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range result.Sources {
				if s.Path != "gradle.properties" {
					continue
				}
				if !tc.want || len(s.Dependencies) != 1 {
					t.Fatal(s)
				}
				d := s.Dependencies[0]
				if d.Name != "org.demo:codec" || d.VersionConstraint != "[2.1]" || d.SourceGroup != "codecVersion" {
					t.Fatal(d)
				}
				return
			}
			if tc.want {
				t.Fatal("missing property source")
			}
		})
	}
}

func TestScanGradlePluginAndPlatformProperties(t *testing.T) {
	root := t.TempDir()
	const plugin = `plugins {
 id "org.example.demo" version "${toolVersion}" apply false
}`
	const platform = `val groupId: String by project
val artifactId: String by project
val bomVersion: String by project
dependencies {
 implementation(enforcedPlatform("${groupId}:${artifactId}:${bomVersion}"))
}`
	for _, dir := range []string{"plugin", "platform", "shadow", "remapped"} {
		settings, build, script := "", "build.gradle", plugin
		switch dir {
		case "platform", "shadow":
			build, script = "build.gradle.kts", platform
			if dir == "shadow" {
				script = "val groupId = other\n" + script
			}
		case "remapped":
			settings = `pluginManagement { resolutionStrategy { eachPlugin { useModule("org:other:1") } } }`
		}
		mustWriteFile(t, filepath.Join(root, dir, "settings.gradle"), settings)
		mustWriteFile(t, filepath.Join(root, dir, build), script)
		mustWriteFile(t, filepath.Join(root, dir, "gradle.properties"), "toolVersion=1.2\ngroupId=org.example\nartifactId=bom\nbomVersion=3.4\n")
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, s := range result.Sources {
		if s.Detector == "java-gradle-properties" && s.Path != "plugin/gradle.properties" && s.Path != "platform/gradle.properties" {
			t.Fatal(s)
		}
	}
	for dir, name := range map[string]string{"plugin": "org.example.demo:org.example.demo.gradle.plugin", "platform": "org.example:bom"} {
		s := sourceForPath(t, result, dir+"/gradle.properties")
		d := dependencyByName(t, s.Dependencies, name)
		if d.VersionConstraint != map[string]string{"plugin": "[1.2]", "platform": "[3.4]"}[dir] {
			t.Fatal(d)
		}
	}
}
