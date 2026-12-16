package analyze

import (
	"path/filepath"
	"testing"
)

func TestGradleAppliedVersions(t *testing.T) {
	for _, tc := range []struct{ name, script, assignment, importer, apply, consumer, body, coord string }{
		{"map", "config.gradle", "ext.versions = [\n lib: '1.2'\n]", "build.gradle", "apply from: 'config.gradle'", "app/build.gradle", "dependencies {\n implementation \"org.demo:lib:${versions.lib}\"\n}", "org.demo:lib"},
		{"plugin", "scripts/tools.gradle", "ext.versions = [\n tool: '1.2'\n]", "settings.gradle", "pluginManagement {\n apply from: 'scripts/tools.gradle'\n plugins {\n id 'org.demo' version versions.tool\n }\n}", "", "", "org.demo:org.demo.gradle.plugin"},
		{"kotlin", "versions.gradle.kts", "val libVersion by extra(\"1.2\")", "build.gradle.kts", "apply(from = \"versions.gradle.kts\")", "app/build.gradle.kts", "val libVersion: String by rootProject.extra\ndependencies {\n api(\"org.demo:lib:$libVersion\")\n}", "org.demo:lib"},
		{"catalog", "dependencies.gradle", "ext {\n versions = [:]\n libraries = [:]\n}\nversions.lib = '1.2'\nlibraries.tools = [\n \"org.demo:lib:${versions.lib}\"\n]", "build.gradle", "apply from: 'dependencies.gradle'", "", "", "org.demo:lib"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(p, s string) { mustWriteFile(t, filepath.Join(root, p), s+"\n") }
			if tc.importer != "settings.gradle" {
				write("settings.gradle", "include ':app'")
			}
			write(tc.importer, tc.apply)
			write(tc.script, tc.assignment)
			if tc.consumer != "" {
				write(tc.consumer, tc.body)
			}
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			s := sourceForPath(t, result, tc.script)
			d := dependencyByName(t, s.Dependencies, tc.coord)
			if d.VersionConstraint != "[1.2]" || d.Relationship != RelationshipInconclusive || d.PackageType != "maven" {
				t.Fatal(d)
			}
		})
	}
}

func TestGradleAppliedVersionsExcludeAmbiguousLinks(t *testing.T) {
	const apply = "apply from: 'config.gradle'"
	const decl = "ext.versions = [\n lib: '1.2'\n]"
	const include = "include ':app'"
	for _, tc := range []struct{ name, root, config, settings, child string }{
		{"conditional", "if (enabled)\n" + apply, decl, include, ""},
		{"duplicate", apply, decl + "\nversions.lib = '2.0'", include, ""},
		{"indexed write", apply, decl + "\nversions['lib'] = newVersion", include, ""},
		{"shadow", apply, decl, include, "def versions = [:]"},
		{"remap", apply, decl, include + "\nproject(':app').projectDir = file('other')", ""},
		{"outside build", apply, decl, "include ':other'", ""},
		{"comment", "/*\n" + apply + "\n*/", decl, include, ""},
		{"another script", apply + "\napply from: 'other.gradle'", decl, include, ""},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			for path, body := range map[string]string{"settings.gradle": tc.settings, "build.gradle": tc.root, "config.gradle": tc.config, "other.gradle": decl, "app/build.gradle": tc.child + "\ndependencies {\n implementation \"org.demo:lib:${versions.lib}\"\n}"} {
				mustWriteFile(t, filepath.Join(root, path), body+"\n")
			}
			got, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			for _, s := range got.Sources {
				if s.Detector == "java-gradle-script" {
					t.Fatal(s)
				}
			}
		})
	}
}
