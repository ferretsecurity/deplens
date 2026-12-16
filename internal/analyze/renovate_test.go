package analyze

import "testing"

func TestRenovatePreset(t *testing.T) {
	for _, raw := range []string{"github>team", "github>org/team/repo", "local>org/repo#", "github>org/repo//../config", "gitlab>team/$NAME", "local>org/repo:", "github>org/repo#{{branch}}", "github>org/repo//", "github>../repo", "https://example.org"} {
		if _, ok := renovateDependency(raw); ok {
			t.Errorf("accepted %q", raw)
		}
	}
	got, err := (renovateParser{}).Analyze("renovate.json5", []byte(`{
 // The two slashes in the preset are literal.
 "extends":["github>org/config//go#release/v1","local>org/$DYNAMIC",],
 "packageRules":[{"extends":["github>other/config"]}],
 }`))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "org/config" || d.Attributes["source_path"] != "go" || d.Attributes["source_ref"] != "release/v1" || d.Version != "" {
		t.Fatal(d)
	}
}

func TestRenovateJSON5(t *testing.T) {
	config := `{ $schema: 'https://example.org', _key2:true, description:'it\'s "quoted"', extends /* key */ : ['github>org/config//go',], }`
	got, err := (renovateParser{}).Analyze("renovate.json5", []byte(config))
	if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Raw != "github>org/config//go" {
		t.Fatal(got, err)
	}
	for path, doc := range map[string]string{
		"renovate.json":    config,
		"renovate.jsonc":   config,
		"a/renovate.json5": `{ext/**/ends:['github>org/config']}`,
		"b/renovate.json5": `{description:'extends: ["github>org/config"]'}`,
		"c/renovate.json5": `{extends:['github>org/config]}`,
		"d/renovate.json5": `{extends:['github>org/' + name]}`,
	} {
		got, err := (renovateParser{}).Analyze(path, []byte(doc))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(path, got, err)
		}
	}
}
