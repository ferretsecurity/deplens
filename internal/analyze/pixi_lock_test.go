package analyze

import (
	"strings"
	"testing"
)

func TestPixiLockRequiresAnExplicitSelectedPyPIArtifact(t *testing.T) {
	const artifact = "https://packages.example/download/example-1.0-py3-none-any.whl"
	const selection = "pypi: " + artifact
	const row = "- " + selection + "\n  name: example\n  version: '1.0'\n"

	for _, tc := range []struct {
		name       string
		selection  string
		packages   string
		want       bool
		incomplete bool
	}{
		{name: "selected artifact", selection: selection, packages: row, want: true},
		{name: "URL spelling must match", selection: selection + "?alternate", packages: row, incomplete: true},
		{name: "no artifact at selected URL", selection: selection, packages: strings.Replace(row, artifact, artifact+"?different", 1), incomplete: true},
		{name: "Conda selection", selection: "conda: " + artifact, packages: row},
		{name: "Conda source selection", selection: "conda_source: " + artifact, packages: row},
		{name: "malformed selection", selection: "pypi: [" + artifact + "]", packages: row, incomplete: true},
		{name: "mixed selection types", selection: selection + "\n        conda: " + artifact, packages: row, incomplete: true},
		{name: "Conda artifact", selection: selection, packages: strings.Replace(row, "pypi:", "conda:", 1), incomplete: true},
		{name: "mixed artifact types", selection: selection, packages: row + "  conda_source: " + artifact + "\n", incomplete: true},
		{name: "legacy package row", selection: selection, packages: "- kind: pypi\n  url: " + artifact + "\n  name: example\n  version: '1.0'\n", incomplete: true},
		{name: "missing name", selection: selection, packages: strings.Replace(row, "  name: example\n", "", 1), incomplete: true},
		{name: "missing version", selection: selection, packages: strings.Replace(row, "  version: '1.0'\n", "", 1), incomplete: true},
		{name: "null version", selection: selection, packages: strings.Replace(row, "'1.0'", "null", 1), incomplete: true},
		{name: "plain numeric version", selection: selection, packages: strings.Replace(row, "'1.0'", "1.0", 1), want: true},
		{name: "non-scalar version", selection: selection, packages: strings.Replace(row, "'1.0'", "['1.0']", 1), incomplete: true},
		{name: "invalid version", selection: selection, packages: strings.Replace(row, "'1.0'", "'>=1.0'", 1), incomplete: true},
		{name: "duplicate artifact", selection: selection, packages: row + row, incomplete: true},
		{name: "conflicting artifact", selection: selection, packages: row + strings.Replace(row, "'1.0'", "'2.0'", 1), incomplete: true},
		{name: "duplicate incomplete artifact", selection: selection, packages: row + "- " + selection + "\n", incomplete: true},
		{name: "editable artifact", selection: selection, packages: row + "  editable: true\n"},
		{name: "malformed explicitly tagged editable flag", selection: selection, packages: row + "  editable: !!bool maybe\n", incomplete: true},
		{name: "noneditable artifact", selection: selection, packages: row + "  editable: false\n", want: true},
		{name: "local path", selection: "pypi: ../example.whl", packages: strings.Replace(row, artifact, "../example.whl", 1)},
		{name: "file URL", selection: "pypi: file:///tmp/example.whl", packages: strings.Replace(row, artifact, "file:///tmp/example.whl", 1)},
		{name: "Git URL", selection: "pypi: git+https://packages.example/example.whl", packages: strings.Replace(row, artifact, "git+https://packages.example/example.whl", 1)},
		{name: "project URL", selection: "pypi: https://packages.example/example", packages: strings.Replace(row, artifact, "https://packages.example/example", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := "version: 7\nenvironments:\n  default:\n    packages:\n      linux-64:\n      - " + tc.selection + "\npackages:\n" + tc.packages
			result, err := (pixiLockParser{}).Analyze("pixi.lock", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			var want []DependencyReference
			if tc.want {
				want = []DependencyReference{{Raw: "example==1.0", Name: "example", Version: "1.0"}}
			}
			if tc.want && result.Analysis != completeAnalysis(want) {
				t.Fatalf("analysis = %+v, want present and complete", result.Analysis)
			}
			if tc.incomplete && (result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported}) ||
				len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != incompleteExtractionCode) {
				t.Fatalf("result = %+v, want unsupported extraction with a diagnostic", result)
			}
			if result.Recognized != (tc.want || tc.incomplete) || !equalDependencies(result.Dependencies, want) {
				t.Fatalf("result = %+v, want dependencies %+v", result, want)
			}
		})
	}
}

func TestPixiLockUnsupportedEmptySchema(t *testing.T) {
	for _, version := range []string{"4", "8"} {
		content := "version: " + version + "\nenvironments: {}\npackages: []\n"
		result, err := (pixiLockParser{}).Analyze("pixi.lock", []byte(content))
		if err != nil || !result.Recognized || result.Analysis != identifiedAnalysis() ||
			len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != "unsupported-lockfile-version" {
			t.Fatalf("version %s: result = %+v, error = %v", version, result, err)
		}
	}
}

func TestPixiLockRecognition(t *testing.T) {
	for _, tc := range []struct {
		name    string
		content string
		failed  bool
	}{
		{name: "empty file"},
		{name: "empty lock", content: "version: 7\nenvironments: {}\npackages: []\n"},
		{name: "foreign Conda lock", content: "version: 7\nmetadata: {}\npackage: []\n"},
		{name: "foreign package mapping", content: "version: 7\nenvironments: {}\npackages: {}\n"},
		{name: "invalid YAML", content: "version: 7\npackages: [\n", failed: true},
		{name: "malformed environment", content: "version: 7\nenvironments: {default: {packages: []}}\npackages: []\n", failed: true},
		{name: "duplicate YAML key", content: "version: 7\nenvironments: {}\npackages: [{name: first, name: second}]\n", failed: true},
		{name: "two documents", content: "version: 7\nenvironments: {}\npackages: []\n---\n{}\n", failed: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			result, err := (pixiLockParser{}).Analyze("pixi.lock", []byte(tc.content))
			if (err != nil) != tc.failed || result.Recognized || len(result.Dependencies) != 0 {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
		})
	}
}

func TestPixiLockResolvesAliasesBeforeJoining(t *testing.T) {
	const seed = `version: 7
artifacts:
  version: &release 1.10
  selected: &selected {pypi: &artifact https://packages.example/example-1.10-py3-none-any.whl}
  other: &other {pypi: https://packages.example/other-2-py3-none-any.whl, name: other, version: 2}
environments:
  default:
    packages:
      linux-64:
      - *selected
      - pypi: https://packages.example/other-2-py3-none-any.whl
packages:
- pypi: *artifact
  name: example
  version: *release
- *other
`
	parser := pixiLockParser{}
	result, err := parser.Analyze("pixi.lock", []byte(seed))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "example==1.10", Name: "example", Version: "1.10"},
		{Raw: "other==2", Name: "other", Version: "2"},
	}
	if result.Analysis != completeAnalysis(want) || !equalDependencies(result.Dependencies, want) {
		t.Fatalf("result = %+v, want complete extraction of %+v", result, want)
	}

	const duplicate = "- pypi: *artifact\n  name: example\n  version: '2'\n"
	result, err = parser.Analyze("pixi.lock", []byte(seed+duplicate))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) ||
		!equalDependencies(result.Dependencies, want[1:]) || len(result.Diagnostics) != 1 ||
		!strings.Contains(result.Diagnostics[0].Message, "multiple package records") {
		t.Fatalf("result = %+v, want partial extraction of %+v", result, want[1:])
	}
}

func TestPixiLockRejectsAliasedDuplicatePlatform(t *testing.T) {
	const content = `version: 7
platform: &platform linux-64
environments:
  default:
    packages:
      linux-64: []
      *platform: []
packages: []
`
	_, err := (pixiLockParser{}).Analyze("pixi.lock", []byte(content))
	if err == nil || !strings.Contains(err.Error(), `duplicate key "linux-64"`) {
		t.Fatalf("error = %v, want duplicate platform key", err)
	}
}
