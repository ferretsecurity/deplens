package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestGradleInheritedVersions(t *testing.T) {
	result, err := Scan("../../testdata/gradle/inheritance", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	script := sourceForPath(t, result, "versions.gradle")
	if len(script.Dependencies) != 1 {
		t.Fatal(script)
	}
	link := script.Dependencies[0]
	if link.Name != "org.example:client" || link.SourceGroup != "clientVersion" || link.Raw != `clientVersion = "1.3.0"` || link.VersionConstraint != "[1.3.0]" || link.Relationship != RelationshipInconclusive {
		t.Fatal(link)
	}
	s := sourceForPath(t, result, "app/build.gradle")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	for _, tc := range []struct{ name, raw, version string }{
		{"org.example:codec", "org.example:codec:$codecVersion", "[2.4.0]"},
		{"org.example:client", "org.example:client:${clientVersion}", "[1.3.0]"},
	} {
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.Raw != tc.raw || d.VersionConstraint != tc.version {
			t.Fatal(d)
		}
	}
}

func TestGradleInheritanceBoundaries(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const use = "dependencies {\n implementation \"org.example:codec:$codecVersion\"\n}"
	const root = "ext.codecVersion = '2.4.0'\n"
	for _, tc := range []struct{ name, path, content string }{
		{"other project", "settings.gradle", "include ':other'"},
		{"comment", "settings.gradle", "// include ':app'"},
		{"conditional", "settings.gradle", "if (enabled)\ninclude ':app'"},
		{"remapped", "settings.gradle", "include ':app'\nproject(':app').projectDir=file('other')"},
		{"nested build", "app/settings.gradle", ""},
		{"local properties", "app/gradle.properties", "codecVersion=3.0"},
		{"escaped property key", "gradle.properties", "codec\\u0056ersion=3.0"},
		{"root properties", "gradle.properties", "codecVersion=3.0"},
		{"local variable", "app/build.gradle", "def codecVersion = lookup()\n" + use},
		{"private variable", "build.gradle", "def codecVersion = '2.4.0'"},
		{"conflict", "build.gradle", root + "apply from: 'versions.gradle'"},
		{"conditional definition", "build.gradle", "if (enabled)\n" + root},
		{"conditional application", "build.gradle", "if (enabled) {\napply from: 'versions.gradle'\n}"},
		{"computed", "build.gradle", root + " + suffix"},
		{"shadowed inherited extra", "app/build.gradle", "project.ext.set('codecVersion', lookup())\n" + use},
		{"computed extra key", "app/build.gradle", "project.ext.set(key, lookup())\n" + use},
		{"indirect write", "build.gradle", root + "ext['codecVersion'] = getVersion()"},
		{"quoted root", "build.gradle", "apply from: '$rootDir/versions.gradle'"},
		{"conditional root", "build.gradle", "if (enabled)\n" + `apply from: "$rootDir/versions.gradle"`},
		{"duplicate root", "build.gradle", root + `apply from: "${rootDir}/versions.gradle"`},
		{"local bracket override", "app/build.gradle", root + "ext['codecVersion'] = '8'\n" + use},
		{"bracket override", "app/build.gradle", "ext['codecVersion'] = '8'\n" + use},
		{"buildscript dependency", "app/build.gradle", "buildscript {\n" + use + "\n}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "app"), 0755); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"settings.gradle": "include ':app'", "build.gradle": root, "app/build.gradle": use, "versions.gradle": "ext.codecVersion = '3.0'"}
			files[tc.path] = tc.content
			for p, body := range files {
				if err := os.WriteFile(filepath.Join(dir, p), []byte(body), 0644); err != nil {
					t.Fatal(err)
				}
			}
			result, err := Scan(dir, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			for _, source := range result.Sources {
				if source.Path == "versions.gradle" {
					t.Fatal(source)
				}
			}
			s := sourceForPath(t, result, "app/build.gradle")
			if d := dependencyByName(t, s.Dependencies, "org.example:codec"); d.VersionConstraint != "" {
				t.Fatal(d)
			}
		})
	}
}

func TestGradleRootExtraConsumers(t *testing.T) {
	result, err := Scan("../../testdata/gradle/root-extras", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	root := sourceForPath(t, result, "build.gradle")
	child := sourceForPath(t, result, "zlib/build.gradle")
	if len(root.Dependencies) != 2 || len(child.Dependencies) != 3 {
		t.Fatal(root, child)
	}
	for _, tc := range []struct{ name, key, value, raw string }{
		{"org.example:codec", "codecVersion", "[1.5]", `codecVersion = "1.5"`},
		{"org.example:shared", "sharedVersion", "[2.0]", "sharedVersion = '2.0'"},
	} {
		d := dependencyByName(t, root.Dependencies, tc.name)
		if d.SourceGroup != tc.key || d.VersionConstraint != tc.value || d.Raw != tc.raw || d.Relationship != RelationshipInconclusive {
			t.Fatal(d)
		}
		for _, dep := range child.Dependencies {
			if dep.Name == tc.name && dep.VersionConstraint != tc.value {
				t.Fatal(dep)
			}
		}
	}
	if got := dependencyByName(t, child.Dependencies, "org.example:codec").Raw; got != `"org.example:codec:" + rootProject.codecVersion` {
		t.Fatal(got)
	}
}

func TestGradleRootExtraGuards(t *testing.T) {
	const use = `implementation "org:api:" + rootProject.rev`
	const root = "ext.rev = '2'"
	for _, tc := range []struct{ settings, build, child string }{
		{"include 'other',\n dynamic", root, use},
		{"if (flag)\ninclude 'other',\n 'app'", root, use},
		{"include 'app'", "subprojects {\next {\nrev = '2'\n}\n}", use},
		{"include 'app'", "if (flag) {\nallprojects {\next {\nrev = '2'\n}\n}\n}", use},
		{"include 'app'", root, "def rootProject = other\n" + use},
		{"include 'app'", root, "ext.rev = '8'\n" + use},
		{"include 'app'", root, use + "\n + suffix"},
		{"include 'app'", root, use + ".trim()"},
	} {
		dir := t.TempDir()
		mustWriteFile(t, filepath.Join(dir, "settings.gradle"), tc.settings)
		mustWriteFile(t, filepath.Join(dir, "build.gradle"), tc.build)
		mustWriteFile(t, filepath.Join(dir, "app/build.gradle"), "dependencies {\n"+tc.child+"\n}")
		result, err := Scan(dir, nil, mustLoadDefaultRules(t))
		if err != nil {
			t.Fatal(err)
		}
		for _, s := range result.Sources {
			for _, d := range s.Dependencies {
				if d.VersionConstraint != "" || s.Path == "build.gradle" {
					t.Fatalf("%+v: %+v", tc, d)
				}
			}
		}
	}
}

func TestGradleMappedRootVersions(t *testing.T) {
	const include = "include ':app'\n"
	const mapping = "project(':app').projectDir = file('apps/mobile')"
	for _, tc := range []struct {
		settings, preamble string
		resolve            bool
	}{
		{include + mapping, "kotlinCompilerExtensionVersion rev", true},
		{include + mapping + "\ninclude ':lib'; project(':lib').projectDir = new File('./libs/lib')", "", true},
		{include + "project(':app').projectDir = new File(rootDir, 'apps/mobile')", "", true},
		{mapping, "", false},
		{include + "if (enabled)\n" + mapping, "", false},
		{include + "if (enabled) {\n" + mapping + "\n}", "", false},
		{include + mapping + "\n" + mapping, "", false},
		{include + "include ':apps:mobile'\n" + mapping, "", false},
		{include + "project(':app').projectDir = file(target)", "", false},
		{include + mapping, "def rootProject = other", false},
		{include + mapping, "rootProject.ext.rev = '3'", false},
	} {
		dir := t.TempDir()
		mustWriteFile(t, filepath.Join(dir, "settings.gradle"), tc.settings)
		mustWriteFile(t, filepath.Join(dir, "build.gradle"), "ext.rev = '2'")
		mustWriteFile(t, filepath.Join(dir, "apps/mobile/build.gradle"), tc.preamble+`
dependencies {
    implementation "org:api:${rootProject.ext.rev}"
    api "org:lib:$rootProject.rev"
}`)
		result, err := Scan(dir, nil, mustLoadDefaultRules(t))
		if err != nil {
			t.Fatal(err)
		}
		want := ""
		if tc.resolve {
			want = "[2]"
		}
		child := sourceForPath(t, result, "apps/mobile/build.gradle")
		for _, name := range []string{"org:api", "org:lib"} {
			if dep := dependencyByName(t, child.Dependencies, name); dep.VersionConstraint != want {
				t.Fatalf("%+v: %+v", tc, dep)
			}
			if tc.resolve {
				root := sourceForPath(t, result, "build.gradle")
				if dep := dependencyByName(t, root.Dependencies, name); dep.SourceGroup != "rev" || dep.VersionConstraint != want {
					t.Fatal(dep)
				}
			}
		}
	}
}
