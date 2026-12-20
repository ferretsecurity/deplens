package analyze

import "testing"

func TestDotnetGlobal(t *testing.T) {
	parser := dotnetGlobalParser{}
	for _, src := range []string{`{"SDK":{"version":"1.0.0"}}`, `{"tools":{"sdk":{"version":"9.0.100"}}}`, `{"sdk":{"rollForward":"latestMajor"}}`, `{"sdk":"9.0.100"}`, `{"sdk":`} {
		got, err := parser.Analyze("global.json", []byte(src))
		if err != nil || got.Recognized {
			t.Fatal(src, got, err)
		}
	}
	got, err := parser.Analyze("global.json", []byte(`{
 // Preserve the prerelease constraint even if another entry is invalid.
 "sdk":{"version":"10.0"},
 "msbuild-sdks":{"Acme.Sdk":"2.0.0-beta.3","Invalid SDK":"1.0.0","Dynamic":"$(Version)",},
 }`))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "Acme.Sdk" || d.VersionConstraint != "2.0.0-beta.3" || d.Version != "" {
		t.Fatal(d)
	}
}
