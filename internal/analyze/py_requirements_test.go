package analyze

import (
	"maps"
	"path/filepath"
	"slices"
	"testing"
)

func TestPyRequirementsParserSetsStructuredFields(t *testing.T) {
	parser, _ := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	result, _ := parser.Analyze("requirements.txt", []byte("requests>=2.28.0,<3\nflask==3.0.0\npytest\nfastapi[all]>=0.110; python_version >= '3.10'\n"))
	cases := []struct {
		raw, wantName, wantConstraint string
		wantExtras                    map[string]string
	}{
		{"requests>=2.28.0,<3", "requests", ">=2.28.0,<3", nil},
		{"flask==3.0.0", "flask", "==3.0.0", nil},
		{"pytest", "pytest", "", nil},
		{"fastapi[all]>=0.110; python_version >= '3.10'", "fastapi", ">=0.110", map[string]string{"extras": "all", "marker": "python_version >= '3.10'"}},
	}
	for i, tc := range cases {
		if i >= len(result.Dependencies) {
			t.Fatalf("missing dependency %d", i)
		}
		dep := result.Dependencies[i]
		if dep.Raw != tc.raw {
			t.Errorf("[%d] Raw: got %q want %q", i, dep.Raw, tc.raw)
		}
		if dep.Name != tc.wantName {
			t.Errorf("[%d] Name: got %q want %q", i, dep.Name, tc.wantName)
		}
		if dep.VersionConstraint != tc.wantConstraint {
			t.Errorf("[%d] VersionConstraint: got %q want %q", i, dep.VersionConstraint, tc.wantConstraint)
		}
		if !maps.Equal(dep.Attributes, tc.wantExtras) {
			t.Errorf("[%d] Attributes: got %#v want %#v", i, dep.Attributes, tc.wantExtras)
		}
	}
}

func TestPyRequirementsParserKeepsUnsupportedDeclarationsRaw(t *testing.T) {
	parser, _ := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	for _, raw := range []string{"demo==", "demo=>2", "demo==1 --hash", "demo==not-a-version", "demo==2garbage", "demo>=1.*", "demo~=1", "demo>=1 garbage", "demo[bad extra]>=1", "demo;"} {
		t.Run(raw, func(t *testing.T) {
			result, err := parser.Analyze("requirements.txt", []byte(raw+"\n"))
			if err != nil || len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			dep := result.Dependencies[0]
			if dep.Raw != raw || dep.Name != "" || dep.VersionConstraint != "" || dep.VERS != "" {
				t.Fatalf("unsupported declaration acquired normalized fields: %+v", dep)
			}
		})
	}
}

func TestPyRequirementsParserPreservesQuotedMarkersAndParenthesizedConstraints(t *testing.T) {
	parser, _ := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	result, err := parser.Analyze("requirements.txt", []byte("demo (>=1, <2) ; os_name == 'a # b; --hash=x' # comment\n"))
	if err != nil || len(result.Dependencies) != 1 {
		t.Fatalf("result = %+v, error = %v", result, err)
	}
	dep := result.Dependencies[0]
	if dep.VersionConstraint != "(>=1, <2)" || dep.Attributes["marker"] != "os_name == 'a # b; --hash=x'" {
		t.Fatalf("declaration syntax was lost: %+v", dep)
	}
}

func TestPyRequirementsParserExtractsStaticDependencyLines(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	content := []byte(`
# base runtime deps
requests>=2.31

uvicorn[standard]>=0.30 ; python_version >= "3.11"
`)

	result, err := parser.Analyze("requirements.txt", content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{
		"requests>=2.31",
		`uvicorn[standard]>=0.30 ; python_version >= "3.11"`,
	}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
}

func TestPyRequirementsParserJoinsContinuationLines(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	content := []byte("very-long-package-name>=1.0,\\\n  <2.0\n")
	result, err := parser.Analyze("requirements.txt", content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"very-long-package-name>=1.0,  <2.0"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
}

func TestPyRequirementsParserIgnoresDirectivesAndReturnsConclusiveEmpty(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	content := []byte(`
# generated
--constraint constraints.txt
--index-url https://pypi.example.com/simple
`)

	result, err := parser.Analyze("requirements.txt", content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if result.Dependencies != nil {
		t.Fatalf("expected no dependencies, got %+v", result.Dependencies)
	}
	if result.Analysis.Presence != PresenceAbsent {
		t.Fatalf("expected presence=absent, got %+v", result.Analysis)
	}
	if len(result.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %+v", result.Diagnostics)
	}
}

func TestPyRequirementsParserResolvesNestedIncludes(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	root := filepath.Join("..", "..", "testdata", "python", "requirements-recursive", "requirements.txt")
	content := []byte("-r base.txt\npendulum>=3\n--requirements extras/dev.txt\n")

	result, err := parser.Analyze(root, content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests>=2.31", "urllib3<3", "pendulum>=3", "pytest>=8"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
	if len(result.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %+v", result.Diagnostics)
	}
}

func TestPyRequirementsParserPreservesDuplicatesAcrossIncludes(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	root := filepath.Join("..", "..", "testdata", "python", "requirements-duplicates", "requirements.txt")
	content := []byte("-r base.txt\nrequests>=2.31\n-r extras.txt\n")

	result, err := parser.Analyze(root, content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests>=2.31", "requests>=2.31", "urllib3<3"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
	if len(result.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %+v", result.Diagnostics)
	}
}

func TestPyRequirementsParserWarnsAndKeepsPartialDependenciesForMissingInclude(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	root := filepath.Join("..", "..", "testdata", "python", "requirements-missing-include", "requirements.txt")
	content := []byte("-r missing.txt\nrequests>=2.31\n")

	result, err := parser.Analyze(root, content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests>=2.31"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
	if len(result.Diagnostics) != 1 {
		t.Fatalf("expected one warning, got %+v", result.Diagnostics)
	}
}

func TestPyRequirementsParserWarnsAndReturnsUnknownForUnresolvedIncludesWithoutDependencies(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	root := filepath.Join("..", "..", "testdata", "python", "requirements-missing-include-only", "requirements.txt")
	content := []byte("-r missing.txt\n")

	result, err := parser.Analyze(root, content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if result.Dependencies != nil {
		t.Fatalf("expected no dependencies, got %+v", result.Dependencies)
	}
	if result.Analysis.Presence != PresenceUnknown {
		t.Fatalf("expected unknown presence, got %+v", result.Analysis)
	}
	if len(result.Diagnostics) != 1 {
		t.Fatalf("expected one warning, got %+v", result.Diagnostics)
	}
}

func TestPyRequirementsParserWarnsOnIncludeCycles(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatalf("newPyRequirementsMatcher failed: %v", err)
	}

	root := filepath.Join("..", "..", "testdata", "python", "requirements-cycle", "requirements.txt")
	content := []byte("-r base.txt\n")

	result, err := parser.Analyze(root, content)
	if err != nil {
		t.Fatalf("Match failed: %v", err)
	}
	if !result.Recognized {
		t.Fatalf("expected match")
	}
	if want := []string{"requests>=2.31"}; !slices.Equal(dependencyNames(result.Dependencies), want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
	if result.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", result.Analysis)
	}
	if len(result.Diagnostics) != 1 {
		t.Fatalf("expected one warning, got %+v", result.Diagnostics)
	}
}

func TestPyRequirementsParserPreservesValidPipSyntax(t *testing.T) {
	parser, _ := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	for _, tc := range []struct {
		raw, constraint, hashes string
	}{
		{`demo[]>=1`, ">=1", ""},
		{`demo>=1,`, ">=1,", ""},
		{`demo===foo/bar`, "===foo/bar", ""},
		{`demo==1 --config-settings="build_option=hello world"`, "==1", ""},
		{`demo==1 --hash="sha256:aaa"`, "==1", "sha256:aaa"},
	} {
		t.Run(tc.raw, func(t *testing.T) {
			result, err := parser.Analyze("requirements.txt", []byte(tc.raw+"\n"))
			if err != nil || len(result.Dependencies) != 1 {
				t.Fatalf("result = %+v, error = %v", result, err)
			}
			dep := result.Dependencies[0]
			if dep.Raw != tc.raw || dep.Name != "demo" || dep.VersionConstraint != tc.constraint || dep.OriginKind != OriginRegistry || dep.Attributes["hashes"] != tc.hashes {
				t.Fatalf("valid requirement lost normalization: %+v", dep)
			}
		})
	}
}

func TestPyRequirementsCompactIncludes(t *testing.T) {
	for _, option := range []string{"-rbase.in", "-r base.in", "-r\tbase.in", "--requirement=base.in", "--requirements base.in"} {
		t.Run(option, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "base.in"), "-rnested.in\nrequests==2.32.3\n")
			mustWriteFile(t, filepath.Join(root, "nested.in"), "urllib3<3\n")
			mustWriteFile(t, filepath.Join(root, "requirements.txt"), option+" # included dependencies\n")
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, "requirements.txt")
			if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || !slices.Equal(dependencyNames(source.Dependencies), []string{"urllib3<3", "requests==2.32.3"}) {
				t.Fatalf("source = %+v", source)
			}
		})
	}
	for _, option := range []string{"--requirementbase.in", "--requirementsbase.in", "--require-hashes", "--root-user-action=ignore", "-cbase.in"} {
		result, err := (pyRequirementsMatcher{}).Analyze("requirements.txt", []byte(option+"\n"))
		if err != nil || result.Analysis != (SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 {
			t.Fatalf("Analyze(%q) = %+v, %v", option, result, err)
		}
	}
}

func TestPyRequirementsContinuationPreservesText(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		content, raw, name string
		extraction         ExtractionState
	}{
		{"req\\\nuests==2.32.3\n", "requests==2.32.3", "requests", ExtractionComplete},
		{"req\\\r\nuests==2.32.3\r\n", "requests==2.32.3", "requests", ExtractionComplete},
		{"requests>=1, \\\n  <3\n", "requests>=1,   <3", "requests", ExtractionComplete},
		{"req\\\n uests==2.32.3\n", "req uests==2.32.3", "", ExtractionPartial},
	} {
		t.Run(test.content, func(t *testing.T) {
			result, err := parser.Analyze("requirements.txt", []byte(test.content))
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Dependencies) != 1 || result.Dependencies[0].Raw != test.raw || result.Dependencies[0].Name != test.name || result.Analysis.Extraction != test.extraction {
				t.Fatalf("unexpected result: %+v", result)
			}
		})
	}
}

func TestPyRequirementsContinuationStopsAtComment(t *testing.T) {
	parser, err := newPyRequirementsMatcher(pyRequirementsMatcherConfig{})
	if err != nil {
		t.Fatal(err)
	}
	result, err := parser.Analyze("requirements.txt", []byte(`requests\
# comment \
pytest
`))
	if err != nil {
		t.Fatal(err)
	}
	if got := dependencyNames(result.Dependencies); !slices.Equal(got, []string{"requests", "pytest"}) {
		t.Fatalf("unexpected requirements: %v", got)
	}
}
