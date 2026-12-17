package analyze

import (
	"strings"
	"testing"
)

func TestGradlePropertyScope(t *testing.T) {
	for _, tc := range []struct {
		file, code string
		want       bool
	}{
		{"build.gradle", "", true},
		{"build.gradle", "def v = other", false},
		{"build.gradle", "ext.v = other", false},
		{"build.gradle.kts", "val v: String by project", true},
		{"build.gradle.kts", "val v = other", false},
		{"build.gradle.kts", "val v by project\nval v by project", false},
		{"build.gradle.kts", "", false},
		{"other.gradle", "", false},
	} {
		uses := gradlePropertyUses{}
		uses.record(tc.file, tc.code, []gradlePropertyUse{{key: "v", name: "org:api"}})
		if (len(uses[tc.file]) == 1) != tc.want {
			t.Errorf("%s %q: %v", tc.file, tc.code, uses)
		}
	}
}
func TestGradlePropertyLiterals(t *testing.T) {
	p := gradlePropertiesParser{projects: map[string][]gradlePropertyUse{"gradle.properties": {{key: "v", name: "org:api"}}}}
	for _, text := range []string{"#v=1", "!v=1", "v=1\nv=2", "v=1\nv=dynamic", "v=${other}", "unrelated=abc\\\nv=1", "v=1\\\n.2", "v=1 extra"} {
		got, err := p.AnalyzeInRoot(".", "gradle.properties", []byte(text))
		if err != nil || got.Recognized {
			t.Errorf("%q: %+v %v", text, got, err)
		}
	}
}

func TestGradleSettingsPropertyGuards(t *testing.T) {
	const binding = `def v = providers.gradleProperty("tool.version").get()`
	const plugin = `id "org.example.tool" version v`
	for _, tc := range []struct {
		extra, prefix, suffix string
		want                  bool
	}{
		{"", "", "", true},
		{binding, "", "", false},
		{"", "if (enabled)\n", "", false},
		{"", "// ", "", false},
		{"", "", "useVersion(other)", false},
		{"", "", `if (requested.id.id == "org.example.tool") { useModule("org:other:1") }`, false},
	} {
		file := "settings.gradle"
		script := "pluginManagement {\n" + binding + "\n" + tc.extra + "\nplugins {\n" + tc.prefix + plugin + "\n}\n" + tc.suffix + "\n}"
		text, code, err := jvmBuildLexicalContent(file, script, "Gradle build")
		if err != nil {
			t.Fatal(err)
		}
		uses := gradlePropertyUses{}
		uses.recordExplicit(file, text, code)
		if (len(uses[file]) > 0) != tc.want {
			t.Errorf("%s: %v", script, uses)
		}
	}
}

func TestGradleConstraintPropertyScope(t *testing.T) {
	const managed = "dependencyManagement {\ndependencies {\n" + `dependency "org:api:$v"` + "\n}\n}"
	const forced = "configurations.all {\nresolutionStrategy {\n" + `force "org:api:${v}"` + "\n}\n}"
	const lookup = "dependencies {\n" + `implementation("org:api:${properties["v"]}")` + "\n}"
	for _, tc := range []struct {
		script string
		want   bool
	}{
		{managed, true},
		{"subprojects {\n" + managed + "\n}", true},
		{"buildscript {\n" + forced + "\n}", true},
		{"def v = 'local'\n" + managed, false},
		{`ext[key] = "local"` + "\n" + managed, false},
		{`ext["v"] = "local"` + "\n" + forced, false},
		{`ext["other"] = v` + "\ndetails.useVersion v\n" + forced, true},
		{"if (enabled) {\n" + forced + "\n}", false},
		{"dependencies {\n" + `force "org:api:$v"` + "\n}", false},
		{"dependencyManagement {\ndependencies {\nif (active)\n" + `dependency "org:api:$v"` + "\n}\n}", false},
		{`compileSdk((properties["sdk"] as String).toInt())` + "\n" + lookup, true},
		{`val properties = mapOf("v" to "2")` + "\n" + lookup, false},
		{`properties["v"] = "2"` + "\n" + lookup, false},
		{"kotlin {\nsourceSets {\nval jsMain by getting {\n" + lookup + "\n}\n}\n}", true},
		{"other {\nsourceSets {\ncommonMain {\n" + lookup + "\n}\n}\n}", false},
	} {
		file := "build.gradle"
		if strings.Contains(tc.script, lookup) {
			file += ".kts"
		}
		text, code, err := jvmBuildLexicalContent(file, tc.script, "Gradle build")
		if err != nil {
			t.Fatal(err)
		}
		uses := gradlePropertyUses{}
		uses.recordExplicit(file, text, code)
		got := uses[file]
		if len(got) > 1 || (len(got) == 1) != tc.want || len(got) == 1 && (got[0].name != "org:api" || got[0].key != "v") {
			t.Errorf("%s: %v", tc.script, got)
		}
	}
}

func TestGradlePropertyIndirectWritesPreventInheritance(t *testing.T) {
	for _, code := range []string{"ext[ ] = value", "setProperty( , value)", "ext.set( , value)"} {
		uses := gradlePropertyUses{}
		uses.record("app/build.gradle", code, []gradlePropertyUse{{key: "rev", name: "org:api"}})
		for _, use := range uses["app/build.gradle"] {
			if use.canInherit {
				t.Errorf("%s allowed inheritance", code)
			}
		}
	}
}

func TestGradleInterpolatedPluginScope(t *testing.T) {
	for _, tc := range []struct {
		file, before, version string
		want                  bool
	}{
		{"build.gradle", "", `"${toolVersion}"`, true},
		{"settings.gradle", "", `"$toolVersion"`, true},
		{"build.gradle", "def toolVersion = other", `"$toolVersion"`, false},
		{"build.gradle", "", `'${toolVersion}'`, false},
		{"build.gradle.kts", "", `"$toolVersion"`, false},
		{"settings.gradle", "useModule(other)", `"$toolVersion"`, false},
	} {
		script := tc.before + "\nplugins {\n id(\"org.example.demo\") version " + tc.version + " apply false\n}"
		text, code, err := jvmBuildLexicalContent(tc.file, script, "Gradle build")
		if err != nil {
			t.Fatal(err)
		}
		uses := gradlePropertyUses{}
		uses.recordExplicit(tc.file, text, code)
		if (len(uses[tc.file]) == 1) != tc.want {
			t.Errorf("%s: %v", script, uses)
		}
	}
}
