package analyze

import "testing"

func TestDotnetDepsJSONRequiresRuntimeManifest(t *testing.T) {
	for _, content := range []string{
		`[]`,
		`{"libraries":{"Other/1.0.0":{"type":"package"}}}`,
		`{"runtimeTarget":{"name":"net8.0"},"targets":{"different":{}},"libraries":{}}`,
		`{"runtimeTarget":{"name":"net8.0"},"targets":{"net8.0":null},"libraries":{}}`,
		`{"runtimeTarget":{"name":"net8.0"},"targets":{"net8.0":[]},"libraries":{}}`,
		`{"runtimeTarget":{"name":"net8.0"},"targets":{"net8.0":{}},"libraries":[]}`,
		`{"runtimeTarget":{"name":"net8.0"},"targets":{"net8.0":{}}}`,
	} {
		result, err := (dotnetDepsJSONParser{}).Analyze("Example.deps.json", []byte(content))
		if err != nil || result.Recognized {
			t.Errorf("Analyze(%s) = %+v, %v; want unrecognized", content, result, err)
		}
	}
}

func TestDotnetDepsJSONProjectOnly(t *testing.T) {
	content := []byte(`{
		"runtimeTarget":{"name":".NETStandard,Version=v2.0/"},
		"targets":{".NETStandard,Version=v2.0/":{"Example/1.0.0":{}}},
		"libraries":{"Example/1.0.0":{"type":"project"}}
	}`)
	result, err := (dotnetDepsJSONParser{}).Analyze("Example.deps.json", content)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
		t.Fatalf("result = %+v", result)
	}
}

func TestDotnetDepsJSONMalformedPackageKeys(t *testing.T) {
	content := []byte(`{
		"runtimeTarget":{"name":"net8.0"},
		"targets":{"net8.0":{}},
		"libraries":{
			"Zed/1.0.0/extra":{"type":"package"},
			"Metadata/1.0.0":{"type":"other"},
			"Example/1.2.3-alpha.1+build.4":{"type":"package"},
			"Alias/1.0.0":{"type":"Package"},
			"Assembly/1.0.0":{"type":"reference","Type":"package"},
			"Range/[1.0.0,2.0.0)":{"type":"package"},
			"NoVersion":{"type":"package"},
			"prop":true
		}
	}`)
	result, err := (dotnetDepsJSONParser{}).Analyze("Example.deps.json", content)
	if err != nil {
		t.Fatal(err)
	}
	if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Diagnostics) != 3 {
		t.Fatalf("result = %+v", result)
	}
	want := []DependencyReference{{Raw: "Example/1.2.3-alpha.1+build.4", Name: "Example", Version: "1.2.3-alpha.1+build.4", SourceGroup: "libraries"}}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("dependencies = %+v, want %+v", result.Dependencies, want)
	}
}
