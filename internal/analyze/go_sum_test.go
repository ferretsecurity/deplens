package analyze

import (
	"reflect"
	"testing"
)

func TestGoSumDistinctModuleVersions(t *testing.T) {
	parser, err := newGoSumParser(goSumParserConfig{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parser.Analyze("go.sum", []byte(`example.com/lib/v2 v2.0.0/go.mod h1:mod
example.com/lib v1.0.0 h1:archive
example.com/lib v1.0.0/go.mod h1:mod
example.com/lib v1.0.0 h1:archive
example.com/lib v1.1.0/go.mod h1:only-mod
example.com/lib/v2 v2.0.0 h1:archive
example.com/other v0.0.0-20240101000000-abcdefabcdef/go.mod h1:mod
example.com/legacy v2.0.0+incompatible h1:archive
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "example.com/legacy v2.0.0+incompatible", Name: "example.com/legacy", Version: "v2.0.0+incompatible"},
		{Raw: "example.com/lib v1.0.0", Name: "example.com/lib", Version: "v1.0.0"},
		{Raw: "example.com/lib v1.1.0", Name: "example.com/lib", Version: "v1.1.0"},
		{Raw: "example.com/lib/v2 v2.0.0", Name: "example.com/lib/v2", Version: "v2.0.0"},
		{Raw: "example.com/other v0.0.0-20240101000000-abcdefabcdef", Name: "example.com/other", Version: "v0.0.0-20240101000000-abcdefabcdef"},
	}
	if !reflect.DeepEqual(result.Dependencies, want) {
		t.Fatalf("got %#v, want %#v", result.Dependencies, want)
	}
	if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 {
		t.Fatalf("unexpected result: %+v", result)
	}
}

func TestGoSumEmptyAndMalformed(t *testing.T) {
	for _, tc := range []struct {
		name, content     string
		presence          DependencyPresence
		extraction        ExtractionState
		deps, diagnostics int
	}{
		{"empty", "\n \t\r\n", PresenceAbsent, ExtractionComplete, 0, 0},
		{"malformed", "missing-fields\nexample.com/lib invalid h1:bad\n", PresencePresent, ExtractionUnsupported, 0, 2},
		{"partial", "example.com/lib v1.0.0 h1:ok\r\nbroken\r\n", PresencePresent, ExtractionPartial, 1, 1},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (goSumParser{}).Analyze("go.sum", []byte(tc.content))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: tc.presence, Extraction: tc.extraction}) || len(result.Dependencies) != tc.deps || len(result.Diagnostics) != tc.diagnostics {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}
