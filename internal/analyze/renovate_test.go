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
