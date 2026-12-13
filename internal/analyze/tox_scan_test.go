package analyze

import (
	"os"
	"path/filepath"
	"strings"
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

func TestScanToxMalformedINI(t *testing.T) {
	for _, test := range []struct {
		name, input, diagnostic string
	}{
		{"duplicate ignored option", "[testenv]\ndescription = one\ndescription = two\ndeps = pytest==8.2.0\n", "duplicate description in [testenv] at line 3"},
		{"duplicate ignored section", "[tox]\nname = one\n[tox]\nname = two\n[testenv]\ndeps = pytest==8.2.0\n", "duplicate [tox] at line 3"},
		{"broken header after pin", "[testenv]\ndeps = pytest==8.2.0\n[broken\n", "malformed section header at line 3"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "tox.ini"), []byte(test.input), 0600); err != nil {
				t.Fatal(err)
			}
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("expected one source, got %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Detector != "python-tox" || source.Analysis.Extraction != ExtractionFailed || len(source.Dependencies) != 0 {
				t.Fatalf("expected failed Tox extraction with no dependencies, got %+v", source)
			}
			if len(source.Diagnostics) != 1 || source.Diagnostics[0].Code != "source-analysis-failed" ||
				!strings.HasSuffix(source.Diagnostics[0].Message, test.diagnostic) {
				t.Fatalf("expected a parse diagnostic ending in %q, got %+v", test.diagnostic, source.Diagnostics)
			}
		})
	}
}
