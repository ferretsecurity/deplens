package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanDotnetTools(t *testing.T) {
	root := t.TempDir()
	data, err := os.ReadFile("../../testdata/dotnet-tools/dotnet-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{"dotnet-tools.json", ".config/dotnet-tools.json", "dotnet-tools.json.bak"} {
		mustWriteFile(t, filepath.Join(root, p), string(data))
	}
	mustWriteFile(t, filepath.Join(root, "old/.config/dotnet-tools.json"), "invalid")
	mustWriteFile(t, filepath.Join(root, "other/dotnet-tools.json"), "invalid")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 3 {
		t.Fatal(result, err)
	}
	for _, p := range []string{"dotnet-tools.json", ".config/dotnet-tools.json"} {
		s := sourceForPath(t, result, p)
		if s.Detector != "dotnet-tools-manifest" || len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionComplete {
			t.Fatal(s)
		}
		d := dependencyByName(t, s.Dependencies, "Example.Tool")
		if d.VersionConstraint != "1.0.0-beta.2" || d.PackageType != "nuget" || d.Scope != ScopeDevelopment || d.Relationship != RelationshipDirect || d.SourceGroup != "tools" || d.OriginKind != OriginRegistry {
			t.Fatal(d)
		}
	}
	old := sourceForPath(t, result, "old/.config/dotnet-tools.json")
	if old.Analysis != identifiedAnalysis() || len(old.Dependencies) != 0 {
		t.Fatal(old)
	}
}
