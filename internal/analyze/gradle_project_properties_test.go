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
		uses.record(tc.file, tc.code, []gradlePropertyUse{{"v", "org:api"}})
		if (len(uses[tc.file]) == 1) != tc.want {
			t.Errorf("%s %q: %v", tc.file, tc.code, uses)
		}
	}
}
func TestGradlePropertyLiterals(t *testing.T) {
	p := gradlePropertiesParser{projects: map[string][]gradlePropertyUse{"gradle.properties": {{"v", "org:api"}}}}
	for _, text := range []string{"#v=1", "!v=1", "v=1\nv=2", "v=1\nv=dynamic", "v=${other}", "unrelated=abc\\\nv=1", "v=1\\\n.2", "v=1 extra"} {
		got, err := p.AnalyzeInRoot(".", "gradle.properties", []byte(text))
		if err != nil || got.Recognized {
			t.Errorf("%q: %+v %v", text, got, err)
		}
	}
}
