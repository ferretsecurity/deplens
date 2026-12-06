package analyze

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestScanExtractsGoSumWithIntegrityRole(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "go", "sum-with-deps"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("unexpected sources: %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Path != "go.sum" || source.Detector != "go-sum" || source.Form != FormChecksumFile || !reflect.DeepEqual(source.Roles, []SourceRole{RoleIntegrity}) || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected source: %+v", source)
	}
	want := []DependencyReference{
		{PackageType: "golang", Raw: "example.com/lib v1.0.0", Name: "example.com/lib", Version: "v1.0.0"},
		{PackageType: "golang", Raw: "example.com/lib v1.1.0", Name: "example.com/lib", Version: "v1.1.0"},
		{PackageType: "golang", Raw: "example.com/lib/v2 v2.0.0", Name: "example.com/lib/v2", Version: "v2.0.0"},
	}
	if !reflect.DeepEqual(source.Dependencies, want) {
		t.Fatalf("got %+v, want %+v", source.Dependencies, want)
	}
}
