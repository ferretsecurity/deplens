package analyze

import (
	"fmt"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestYarnLockClassicParserSetsStructuredFields(t *testing.T) {
	parser, _ := newYarnLockParser(yarnLockMatcherConfig{})
	result, _ := parser.Analyze("yarn.lock", []byte(`# yarn lockfile v1

react@^18.0.0:
  version "18.0.0"
`))
	if len(result.Dependencies) != 1 {
		t.Fatalf("expected 1 dep, got %d", len(result.Dependencies))
	}
	dep := result.Dependencies[0]
	if dep.Raw != "react@18.0.0" {
		t.Errorf("Raw: got %q", dep.Raw)
	}
	if dep.Name != "react" {
		t.Errorf("Name: got %q", dep.Name)
	}
	if dep.Version != "18.0.0" {
		t.Errorf("Version: got %q", dep.Version)
	}
}

func TestYarnLockClassicKeepsSelectorNameWithoutAnNPMAliasTarget(t *testing.T) {
	for _, specifier := range []string{
		"npm:",
		"npm:@^1",
		"npm:^1",
		"npm:target",
		"npm:@scope/target",
		"npm:@scope/@^1",
		"npm:target@",
		"npm:target@   ",
		"npm:target@^",
		"npm:target@>= <2",
		"npm:target@^1 || ",
		"npm:target@file:./target",
		"npm:target@https://example.com/target.tgz",
		"npm:target@npm:other@^1",
		"file:./package@npm:target",
		"link:./package@npm:target",
		"workspace:./package@npm:target",
	} {
		t.Run(specifier, func(t *testing.T) {
			content := "# yarn lockfile v1\n\n\"example@" + specifier + "\":\n  version \"1.2.3\"\n"
			got := parseClassicYarnLockDependencies(content, false)
			want := []DependencyReference{{Raw: "example@1.2.3", Name: "example", Version: "1.2.3"}}
			if !equalDependencies(got, want) {
				t.Fatalf("unexpected dependencies: got %+v want %+v", got, want)
			}
		})
	}
}

func TestYarnLockAnalyzeDependencySourceExtractsClassicEntries(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `# yarn lockfile v1

left-pad@^1.3.0:
	version "1.3.0"

lodash@^4.17.0, lodash@~4.17.21:
	version "4.17.21"
`)

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if got != DetectorID("js-yarn") {
		t.Fatalf("unexpected dependency source type: got %q", got)
	}
	if want := []string{"left-pad@1.3.0", "lodash@4.17.21"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceDeduplicatesClassicSelectors(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `# yarn lockfile v1

left-pad@^1.3.0, left-pad@~1.3.0:
	version "1.3.0"

left-pad@1.3.0:
	version "1.3.0"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"left-pad@1.3.0"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceClassicFallsBackToNameWhenVersionMissing(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `# yarn lockfile v1

left-pad@^1.3.0:
	resolved "https://registry.yarnpkg.com/left-pad/-/left-pad-1.3.0.tgz"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"left-pad"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceClassicEmitsMixedVersionedAndVersionMissingEntries(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `# yarn lockfile v1

left-pad@^1.3.0:
	version "1.3.0"

lodash@^4.17.0:
	resolved "https://registry.yarnpkg.com/lodash/-/lodash-4.17.21.tgz"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"left-pad@1.3.0", "lodash"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceExtractsClassicScopedGroupedSelectors(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `# yarn lockfile v1

"@babel/code-frame@^7.0.0", "@babel/code-frame@^7.27.1":
	version "7.27.1"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"@babel/code-frame@7.27.1"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceClassicHeaderOnlyIsConclusiveEmpty(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, "# yarn lockfile v1\n")

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if got != DetectorID("js-yarn") {
		t.Fatalf("unexpected dependency source type: got %q", got)
	}
	if deps != nil {
		t.Fatalf("expected no dependencies, got %+v", deps)
	}
	if present == nil || *present {
		t.Fatalf("expected presence=absent, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceExtractsModernEntries(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `__metadata:
  version: 8
  cacheKey: 10

"react@npm:^18.3.1":
  version: "18.3.1"
  resolution: "react@npm:18.3.1"

"typescript@patch:typescript@npm%3A5.4.5#~builtin<compat/typescript>":
  version: "5.4.5"
  resolution: "typescript@patch:typescript@npm%3A5.4.5#~builtin<compat/typescript>"

"@babel/code-frame@npm:^7.27.1":
  version: "7.27.1"
  resolution: "@babel/code-frame@npm:7.27.1"
`)

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if got != DetectorID("js-yarn") {
		t.Fatalf("unexpected dependency source type: got %q", got)
	}
	if want := []string{"@babel/code-frame@7.27.1", "react@18.3.1", "typescript@5.4.5"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceModernFallsBackToNameWhenVersionMissing(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `__metadata:
  version: 8
  cacheKey: 10

"string-width@npm:^4.2.3":
  resolution: "string-width@npm:4.2.3"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"string-width"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceModernGroupedSelectorsFallBackToNameWithoutResolution(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `__metadata:
  version: 8
  cacheKey: 10

" left-pad@npm:^1.3.0, left-pad@npm:~1.3.0 ":
  version: "1.3.0"

" @babel/core@npm:^7.0.0, @babel/core@npm:^7.27.0 ":
  version: "7.27.0"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"@babel/core@7.27.0", "left-pad@1.3.0"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceModernMatchesWithLeadingCommentPreamble(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `# This file is generated by running "yarn install"
# Manual changes might be lost
__metadata:
  version: 8
  cacheKey: 10

"react@npm:^18.3.1":
  version: "18.3.1"
  resolution: "react@npm:18.3.1"
`)

	_, deps, present, _, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if want := []string{"react@18.3.1"}; !slices.Equal(dependencyNames(deps), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", deps, want)
	}
	if present == nil || !*present {
		t.Fatalf("expected presence=present, got %+v", present)
	}
}

func TestYarnLockAnalyzeDependencySourceModernMetadataOnlyIsConclusiveEmpty(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `__metadata:
  version: 8
  cacheKey: 10
`)

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if got != DetectorID("js-yarn") {
		t.Fatalf("unexpected dependency source type: got %q", got)
	}
	if deps != nil {
		t.Fatalf("expected no dependencies, got %+v", deps)
	}
	if present == nil || *present {
		t.Fatalf("expected presence=absent, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceRejectsMalformedModernYAML(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `__metadata:
  version: 8
"react@npm:^18.3.1"
  version: "18.3.1"
`)

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("expected warning, got error: %v", err)
	}
	if !ok || got != DetectorID("js-yarn") {
		t.Fatalf("expected yarn warning match, got detector=%q ok=%v", got, ok)
	}
	if deps != nil || present != nil {
		t.Fatalf("expected no dependency result, got deps=%+v presence=%+v", deps, present)
	}
	if len(diagnosticMessages) != 1 || !strings.Contains(diagnosticMessages[0], "yarn.lock") {
		t.Fatalf("expected warning to mention yarn.lock, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceRejectsStructurallyInvalidModernEntry(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `__metadata:
  version: 8
  cacheKey: 10

"react@npm:^18.3.1": oops
`)

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("expected warning, got error: %v", err)
	}
	if !ok || got != DetectorID("js-yarn") {
		t.Fatalf("expected yarn warning match, got detector=%q ok=%v", got, ok)
	}
	if deps != nil || present != nil {
		t.Fatalf("expected no dependency result, got deps=%+v presence=%+v", deps, present)
	}
	if len(diagnosticMessages) != 1 || !strings.Contains(diagnosticMessages[0], "yarn.lock") {
		t.Fatalf("expected warning to mention yarn.lock, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceReturnsNoMatchForUnrecognizedContent(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, `not a yarn lockfile
just some text
`)

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if ok {
		t.Fatalf("expected no match, got %q", got)
	}
	if deps != nil {
		t.Fatalf("expected no dependencies, got %+v", deps)
	}
	if present != nil {
		t.Fatalf("expected unknown presence, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceClassicHeaderMatchesWithUTF8BOM(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, "\ufeff# yarn lockfile v1\n")

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if got != DetectorID("js-yarn") {
		t.Fatalf("unexpected dependency source type: got %q", got)
	}
	if deps != nil {
		t.Fatalf("expected no dependencies, got %+v", deps)
	}
	if present == nil || *present {
		t.Fatalf("expected presence=absent, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockAnalyzeDependencySourceClassicHeaderMatchesWithGeneratedPreamble(t *testing.T) {
	ruleset := mustLoadYarnLockRules(t)
	filePath := filepath.Join(t.TempDir(), "yarn.lock")

	mustWriteFile(t, filePath, "# THIS IS AN AUTOGENERATED FILE. DO NOT EDIT THIS FILE DIRECTLY.\n# yarn lockfile v1\n")

	got, deps, present, diagnosticMessages, ok, err := analyzeSourceParts(ruleset, filePath, "yarn.lock")
	if err != nil {
		t.Fatalf("AnalyzeDependencySource failed: %v", err)
	}
	if !ok {
		t.Fatalf("expected match")
	}
	if got != DetectorID("js-yarn") {
		t.Fatalf("unexpected dependency source type: got %q", got)
	}
	if deps != nil {
		t.Fatalf("expected no dependencies, got %+v", deps)
	}
	if present == nil || *present {
		t.Fatalf("expected presence=absent, got %+v", present)
	}
	if diagnosticMessages != nil {
		t.Fatalf("expected no diagnostics, got %+v", diagnosticMessages)
	}
}

func TestYarnLockVersionCompatibility(t *testing.T) {
	parser, _ := newYarnLockParser(yarnLockMatcherConfig{})
	classicEntry := "\nfoo@^1.0.0:\n  version \"1.2.3\"\n"
	berryEntry := "\n\"foo@npm:^1.0.0\":\n  version: \"1.2.3\"\n  resolution: \"foo@npm:1.2.3\"\n"
	for _, tc := range []struct {
		name, header, entry string
		unsupported         bool
	}{
		{"classic v0", "# yarn lockfile v0", classicEntry, false},
		{"classic v1", "# yarn lockfile v1", classicEntry, false},
		{"classic padded v0", "# yarn lockfile v00", classicEntry, false},
		{"classic padded v1", "# yarn lockfile v01", classicEntry, false},
		{"classic v2", "# yarn lockfile v2", classicEntry, true},
		{"classic v10", "# yarn lockfile v10", classicEntry, true},
		{"classic padded v10", "# yarn lockfile v010", classicEntry, true},
		{"classic large version", "# yarn lockfile v999999999999999999999999999999", classicEntry, true},
		{"classic BOM preamble CRLF", "\ufeff# THIS IS AN AUTOGENERATED FILE. DO NOT EDIT THIS FILE DIRECTLY.\r\n# yarn lockfile v99\r", strings.ReplaceAll(classicEntry, "\n", "\r\n"), true},
		{"berry v1", "__metadata:\n  version: 1", berryEntry, false},
		{"berry v2", "__metadata:\n  version: 2", berryEntry, false},
		{"berry v3", "__metadata:\n  version: 3", berryEntry, false},
		{"berry v4", "__metadata:\n  version: 4", berryEntry, false},
		{"berry v5", "__metadata:\n  version: 5", berryEntry, false},
		{"berry v6", "__metadata:\n  version: 6", berryEntry, false},
		{"berry v7", "__metadata:\n  version: 7", berryEntry, false},
		{"berry v8", "__metadata:\n  version: 8", berryEntry, false},
		{"berry v9", "__metadata:\n  version: 9", berryEntry, false},
		{"berry v10", "__metadata:\n  version: 10", berryEntry, false},
		{"berry quoted v8", "__metadata:\n  version: \"8\"", berryEntry, false},
		{"berry v0", "__metadata:\n  version: 0", berryEntry, true},
		{"berry v11", "__metadata:\n  version: 11", berryEntry, true},
		{"berry v99 preamble", "# This file is generated by running \"yarn install\"\n\n__metadata:\n  version: 99", berryEntry, true},
		{"berry missing version", "__metadata:\n  cacheKey: 10", berryEntry, false},
		{"berry null version", "__metadata:\n  version: null", berryEntry, false},
		{"berry empty version", "__metadata:\n  version: \"\"", berryEntry, false},
		{"berry null metadata", "__metadata: null", berryEntry, false},
	} {
		for _, recover := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s/recover=%t", tc.name, recover), func(t *testing.T) {
				content := tc.header + "\n"
				if recover {
					content += tc.entry
				}
				result, err := parser.Analyze("yarn.lock", []byte(content))
				if err != nil || !result.Recognized {
					t.Fatalf("expected recognition, got result=%+v err=%v", result, err)
				}
				wantAnalysis := SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}
				if recover {
					wantAnalysis.Presence = PresencePresent
					want := []DependencyReference{{Raw: "foo@1.2.3", Name: "foo", Version: "1.2.3"}}
					if !equalDependencies(result.Dependencies, want) {
						t.Fatalf("got dependencies=%+v, want %+v", result.Dependencies, want)
					}
				} else if len(result.Dependencies) != 0 {
					t.Fatalf("unexpected dependencies: %+v", result.Dependencies)
				}
				if tc.unsupported {
					wantAnalysis = SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionUnsupported}
					if recover {
						wantAnalysis = SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}
					}
					if len(result.Diagnostics) != 1 || result.Diagnostics[0].Code != "unsupported-lockfile-version" {
						t.Fatalf("expected unsupported version warning, got %+v", result.Diagnostics)
					}
				} else if len(result.Diagnostics) != 0 {
					t.Fatalf("unexpected diagnostics: %+v", result.Diagnostics)
				}
				if result.Analysis != wantAnalysis {
					t.Fatalf("got analysis=%+v, want %+v", result.Analysis, wantAnalysis)
				}
			})
		}
	}
}

func TestYarnLockInvalidVersionStructure(t *testing.T) {
	parser, _ := newYarnLockParser(yarnLockMatcherConfig{})
	for _, content := range []string{
		"__metadata:\n  version: [8]\n",
		"__metadata:\n  version: {major: 8}\n",
		"__metadata: oops\n",
		"__metadata:\n  version: 99\n\"foo@npm:1\": oops\n",
		"__metadata:\n  version: 99\n  invalid: [\n",
	} {
		t.Run(content, func(t *testing.T) {
			if result, err := parser.Analyze("yarn.lock", []byte(content)); err == nil {
				t.Fatalf("expected parse error, got %+v", result)
			}
		})
	}
	for _, content := range []string{
		"foo@^1:\n  version \"1.2.3\"\n",
		"# yarn lockfile vfuture\n",
		"# yarn lockfile v1junk\n",
	} {
		t.Run(content, func(t *testing.T) {
			result, err := parser.Analyze("yarn.lock", []byte(content))
			if err != nil || result.Recognized || len(result.Diagnostics) != 0 {
				t.Fatalf("expected no match, got result=%+v err=%v", result, err)
			}
		})
	}
}

func mustLoadYarnLockRules(t *testing.T) Ruleset {
	t.Helper()

	ruleset, err := loadRules("test.yaml", []byte("rules:\n    - id: js-yarn\n      filename-regex: '^yarn\\.lock$'\n      form: other\n      roles:\n        - inventory\n      analyzer:\n        type: yarn-lock\n"))
	if err != nil {
		t.Fatalf("loadRules failed: %v", err)
	}
	return ruleset
}
