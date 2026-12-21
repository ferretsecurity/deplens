package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanUnityPackagesAtAnyDepth(t *testing.T) {
	for _, prefix := range []string{"", "game", "apps/game"} {
		t.Run(prefix, func(t *testing.T) {
			root := t.TempDir()
			manifestPath := filepath.ToSlash(filepath.Join(prefix, "Packages", "manifest.json"))
			lockPath := filepath.ToSlash(filepath.Join(prefix, "Packages", "packages-lock.json"))
			mustWriteFile(t, filepath.Join(root, manifestPath), `{"dependencies":{"com.unity.textmeshpro":"3.0.6"}}`)
			mustWriteFile(t, filepath.Join(root, lockPath), `{"dependencies":{"com.unity.textmeshpro":{"version":"3.0.6","depth":0,"source":"registry"}}}`)
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 2 {
				t.Fatalf("sources = %+v, want manifest and lockfile", result.Sources)
			}
			manifest := sourceForPath(t, result, manifestPath)
			if manifest.Detector != "unity-packages-manifest" || manifest.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported}) || len(manifest.Dependencies) != 0 {
				t.Fatalf("manifest = %+v", manifest)
			}
			lock := sourceForPath(t, result, lockPath)
			if lock.Detector != "unity-packages-lock" || lock.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}) {
				t.Fatalf("lock = %+v", lock)
			}
		})
	}
}

func TestScanUnityPackagesIgnoresOtherDirectories(t *testing.T) {
	root := t.TempDir()
	for _, dir := range []string{"", "game", "game/OtherPackages", "game/Packages/subdir"} {
		for _, filename := range []string{"manifest.json", "packages-lock.json"} {
			mustWriteFile(t, filepath.Join(root, dir, filename), `{"dependencies":{"com.unity.textmeshpro":"3.0.6"}}`)
		}
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 0 {
		t.Fatalf("unexpected sources: %+v", result.Sources)
	}
}
