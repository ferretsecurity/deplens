package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanJuliaVersionedManifests(t *testing.T) {
	for _, test := range []struct {
		path string
		want bool
	}{
		{"Manifest.toml", true},
		{"Manifest-v1.11.toml", true},
		{"nested/Manifest-v1.12.toml", true},
		{"Manifest-v12.34.toml", true},
		{"Manifest-v1.toml", false},
		{"Manifest-v1.11.0.toml", false},
		{"Manifest-vdev.toml", false},
		{"Manifest-v1.11.toml.bak", false},
	} {
		t.Run(test.path, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, test.path), "julia_version = '1.11.0'\nmanifest_format = '2.0'\n[[deps.Example]]\nuuid = '7876af07-990d-54b4-ab0e-23690620f79a'\nversion = '0.5.5'\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if !test.want {
				if len(result.Sources) != 0 {
					t.Fatalf("unexpected sources: %+v", result.Sources)
				}
				return
			}
			source := sourceForPath(t, result, test.path)
			if source.Detector != "julia-manifest" || source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			want := []DependencyReference{{PackageType: "julia", Raw: "Example@0.5.5", Name: "Example", Version: "0.5.5", SourceGroup: "deps.Example", Attributes: map[string]string{"uuid": "7876af07-990d-54b4-ab0e-23690620f79a"}}}
			if !equalDependencies(source.Dependencies, want) {
				t.Fatalf("dependencies = %+v, want %+v", source.Dependencies, want)
			}
		})
	}
}
