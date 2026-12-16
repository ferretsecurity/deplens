package analyze

import "testing"

func TestScanRenovatePresets(t *testing.T) {
	result, err := Scan("../../testdata/renovate", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "renovate.json")
	if s.Detector != "renovate-config" || len(s.Dependencies) != 3 || s.Analysis.Extraction != ExtractionComplete {
		t.Fatal(s)
	}
	gh := dependencyByName(t, s.Dependencies, "example/.github")
	if gh.Raw != "github>example/.github:base#v1.2.3" || gh.Attributes["preset"] != "base" || gh.Attributes["source_ref"] != "v1.2.3" || gh.OriginKind != OriginGit || gh.SourceGroup != "extends" {
		t.Fatal(gh)
	}
	gl := dependencyByName(t, s.Dependencies, "team/subgroup/config")
	if gl.Attributes["source_path"] != "presets/go.json" || gl.Attributes["platform"] != "gitlab" {
		t.Fatal(gl)
	}
	local := dependencyByName(t, s.Dependencies, "team/config")
	if local.Attributes["platform"] != "local" || len(local.Attributes) != 1 {
		t.Fatal(local)
	}
}

func TestScanRenovateJSON5(t *testing.T) {
	result, err := Scan("../../testdata/renovate-json5", nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatal(result, err)
	}
	s := sourceForPath(t, result, "renovate.json5")
	if s.Detector != "renovate-config" || len(s.Dependencies) != 2 || dependencyByName(t, s.Dependencies, "team/config").Attributes["preset"] != "base" || dependencyByName(t, s.Dependencies, "org/config").Attributes["source_path"] != "go" {
		t.Fatal(s)
	}
}
