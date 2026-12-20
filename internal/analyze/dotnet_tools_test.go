package analyze

import "testing"

func TestDotnetTools(t *testing.T) {
	parser := dotnetToolsParser{}
	got, err := parser.Analyze("dotnet-tools.json", []byte(`{"version":1,"isRoot":false,"tools":{
 "Acme.Tool":{"version":"1.0.0","commands":["alias"]},
 "Empty":{"version":"1.0.0","commands":[]},
 "Dynamic":{"version":"$(Version)","commands":["tool"]},
 "Broken":false}}`))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "Acme.Tool" || d.Raw != "Acme.Tool@1.0.0" || d.VersionConstraint != "1.0.0" || d.Version != "" {
		t.Fatal(d)
	}
	for _, src := range []string{`{"version":2,"isRoot":true,"tools":{}}`, `{"version":1,"tools":{}}`, `{"version":1,"isRoot":"true","tools":{}}`, `{"version":1,"isRoot":true,"tools":[]}`, `{`} {
		got, err := parser.Analyze("dotnet-tools.json", []byte(src))
		if err != nil || got.Recognized {
			t.Fatal(src, got, err)
		}
	}
}
