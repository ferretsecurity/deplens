package analyze

import "testing"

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
