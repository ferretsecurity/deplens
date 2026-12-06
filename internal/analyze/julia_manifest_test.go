package analyze

import (
	"path/filepath"
	"testing"
)

func TestJuliaManifestFixtures(t *testing.T) {
	for _, fixture := range []string{"manifest-legacy", "manifest-modern"} {
		t.Run(fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "julia", fixture), nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "Manifest.toml")
			if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("analysis = %+v", source.Analysis)
			}
			prefix := ""
			if fixture == "manifest-modern" {
				prefix = "deps."
			}
			want := []DependencyReference{
				{PackageType: "julia", Raw: "Dates", Name: "Dates", SourceGroup: prefix + "Dates", Attributes: map[string]string{"uuid": "ade2ca70-3891-5945-98fb-dc099432e06a"}},
				{PackageType: "julia", Raw: "JSON@0.21.4", Name: "JSON", Version: "0.21.4", SourceGroup: prefix + "JSON", Attributes: map[string]string{"uuid": "682c06a0-de6a-54ab-a142-c8b1cf79cde6"}},
			}
			if fixture == "manifest-legacy" {
				want = append(want, DependencyReference{PackageType: "julia", Raw: "JSON@0.20.0", Name: "JSON", Version: "0.20.0", SourceGroup: "JSON", Attributes: map[string]string{"uuid": "11111111-1111-1111-1111-111111111111"}})
			}
			sortDependencyReferences(want)
			if !equalDependencies(source.Dependencies, want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
			}
		})
	}
}

func TestJuliaManifestMetadataIsNotAPackage(t *testing.T) {
	parser := juliaManifestParser{}
	for _, content := range []string{
		"",
		"julia_version = '1.11.0'\nmanifest_format = '2.0'\nproject_hash = 'abc'",
		"[metadata]\nversion = '1.0'\nuuid = 'abc'",
		"[deps]\n",
		"[[metadata]]\nversion = '1.0'",
	} {
		result, err := parser.Analyze("Manifest.toml", []byte(content))
		if err != nil {
			t.Fatal(err)
		}
		if result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Dependencies) != 0 {
			t.Fatalf("result = %+v", result)
		}
	}
}

func TestJuliaManifestInvalidVersionIsPartial(t *testing.T) {
	result, err := (juliaManifestParser{}).Analyze("Manifest.toml", []byte("[[deps.JSON]]\nuuid = 'abc'\nversion = 123"))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "JSON" || result.Dependencies[0].Version != "" {
		t.Fatalf("result = %+v", result)
	}
}

func TestJuliaManifestInvalidTOML(t *testing.T) {
	if _, err := (juliaManifestParser{}).Analyze("Manifest.toml", []byte("[[deps.")); err == nil {
		t.Fatal("expected parse error")
	}
}
