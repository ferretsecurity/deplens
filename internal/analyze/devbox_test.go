package analyze

import "testing"

func TestDevboxPackages(t *testing.T) {
	got, err := (devboxParser{}).Analyze("devbox.json", []byte(`{"packages":{"go":"latest","ruby":{"version":"3.4"},"vips.dev":{"platforms":["linux"]},"xz":""}}`))
	if err != nil || len(got.Dependencies) != 4 || got.Analysis.Extraction != ExtractionComplete {
		t.Fatal(got, err)
	}
	for name, v := range map[string]string{"go": "latest", "ruby": "3.4", "vips.dev": "", "xz": ""} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.VersionConstraint != v || d.Version != "" || d.OriginKind != OriginRegistry || d.Scope != ScopeDevelopment {
			t.Fatal(d)
		}
	}
	for _, raw := range []string{`{"packages":["go","bad@","$TOOL","github:missing",null]}`, `{"packages":{"go":"","bad":{"version":123}}}`} {
		got, err := (devboxParser{}).Analyze("devbox.json", []byte(raw))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "go" || got.Analysis.Extraction != ExtractionPartial {
			t.Fatal(got, err)
		}
	}
}
