package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanTox(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "python", "tox")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("expected one source, got %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Path != "tox.ini" || source.Detector != "python-tox" || source.Form != FormAutomationDefinition ||
		source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) {
		t.Fatalf("unexpected Tox source: %+v", source)
	}
	if len(source.Diagnostics) != 3 {
		t.Fatalf("unexpected diagnostics: %+v", source.Diagnostics)
	}
	want := map[string]struct{ group, factor, vers string }{
		"pytest":             {"testenv.deps", "", "vers:pypi/>=7"},
		"importlib-metadata": {"testenv.deps", "py310", "vers:pypi/6.8"},
		"six":                {"testenv.commands_pre", "six19", "vers:pypi/1.9"},
		"keep-me":            {"testenv.commands", "", "vers:pypi/2.1"},
		"coverage":           {"testenv.commands_post", "", "vers:pypi/7.2"},
		"tensorflow":         {"testenv:py{311,313}-vertex-ai.deps", "!old", "vers:pypi/2.12.0"},
		"ruff":               {"testenv:lint.deps", "", "vers:pypi/0.4.0"},
		"packaging":          {"testenv:lint.commands", "!py310,py311-lint", "vers:pypi/23.1"},
	}
	if len(source.Dependencies) != len(want) {
		t.Fatalf("unexpected dependencies: %+v", source.Dependencies)
	}
	for name, expected := range want {
		dep := dependencyByName(t, source.Dependencies, name)
		if dep.SourceGroup != expected.group || dep.Attributes["tox_factor"] != expected.factor || dep.VERS != expected.vers ||
			dep.Scope != ScopeTest || dep.Relationship != RelationshipDirect || dep.OriginKind != OriginRegistry {
			t.Errorf("unexpected %s reference: %+v", name, dep)
		}
	}
	if dep := dependencyByName(t, source.Dependencies, "coverage"); dep.Attributes["extras"] != "toml" ||
		dep.Attributes["marker"] != `python_version >= "3.10"` {
		t.Errorf("unexpected coverage extras or marker: %+v", dep)
	}
}
