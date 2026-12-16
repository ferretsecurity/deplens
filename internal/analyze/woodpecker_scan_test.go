package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanWoodpecker(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/woodpecker", nil, rules)
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, ".woodpecker.yml")
	if s.Detector != "woodpecker" || s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 || dependencyByName(t, s.Dependencies, "postgres").SourceGroup != "services.db.image" {
		t.Fatal(s)
	}
	s = sourceForPath(t, result, ".woodpecker/publish.yaml")
	if s.Detector != "woodpecker-workflow" || s.Analysis.Extraction != ExtractionPartial || len(s.Dependencies) != 1 || s.Dependencies[0].SourceGroup != "clone.git.image" {
		t.Fatal(s)
	}
	root := t.TempDir()
	for _, p := range []string{"woodpecker.yml", ".woodpecker.yaml.bak", ".woodpecker/foo.txt", ".woodpecker/nested/build.yml", "sub/.woodpecker.yaml", "sub/.woodpecker/build.yml"} {
		mustWriteFile(t, filepath.Join(root, p), "steps: [{image: alpine}]")
	}
	result, err = Scan(root, nil, rules)
	if err != nil || len(result.Sources) != 2 {
		t.Fatal(result, err)
	}
	sourceForPath(t, result, "sub/.woodpecker.yaml")
	sourceForPath(t, result, "sub/.woodpecker/build.yml")
}
