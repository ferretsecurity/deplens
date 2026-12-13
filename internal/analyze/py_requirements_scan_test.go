package analyze

import (
	"maps"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestScanCamelCaseRequirements(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "python", "requirements-camelcase")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]struct {
		detector DetectorID
		versions []string
	}{
		"requirementsDev.txt":              {"python-requirements-camelcase", []string{"", "vers:pypi/2.31.0"}},
		"tools/requirementsALL-py3.in":     {"python-requirements-camelcase", []string{"vers:pypi/>=1"}},
		"requirements/requirementsDev.txt": {"python-requirements-dir", []string{""}},
		"requirements.txt":                 {"python-requirements", []string{""}},
	}
	if len(result.Sources) != len(want) {
		t.Fatalf("sources = %+v, want %d", result.Sources, len(want))
	}
	for _, source := range result.Sources {
		expected, ok := want[source.Path]
		if !ok || source.Detector != expected.detector || source.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("unexpected source: %+v", source)
		}
		var versions []string
		for _, dep := range source.Dependencies {
			if dep.Name == "" || dep.PackageType != "pypi" {
				t.Fatalf("unexpected dependency: %+v", dep)
			}
			versions = append(versions, dep.VERS)
		}
		if !slices.Equal(versions, expected.versions) {
			t.Errorf("%s versions = %v, want %v", source.Path, versions, expected.versions)
		}
	}
}

func TestScanCamelCaseRequirementsFilenameBoundaries(t *testing.T) {
	root := t.TempDir()
	for _, path := range []string{
		"requirementsdev.txt", "myrequirementsDev.txt", "app-requirementsDev.txt",
		"RequirementsDev.txt", "requirementsFor Employees.txt", "requirementsDev.md",
		"requirementsDev.txt.bak",
	} {
		mustWriteFile(t, filepath.Join(root, path), "example==1.2.3\n")
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 0 {
		t.Fatalf("sources = %+v, want none", result.Sources)
	}
}

func TestScanRequirementsVersionConstraintOptIn(t *testing.T) {
	rules, err := loadRules("test.yaml", []byte(`
rules:
  - id: guarded
    package-type: pypi
    form: requirements
    roles: [declaration]
    filename-regex: '\.txt$'
    analyzer:
      type: py-requirements
      require-version-constraint: true
  - id: ordinary
    package-type: pypi
    form: requirements
    roles: [declaration]
    filename-regex: '\.txt$'
    analyzer:
      type: py-requirements
`))
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "constrained.txt"), "demo!=1.*\n")
	mustWriteFile(t, filepath.Join(root, "unconstrained.txt"), "demo\ndemo==invalid\n-e demo==1\n")
	result, err := Scan(root, nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 2 || result.Sources[0].Detector != "guarded" || result.Sources[1].Detector != "ordinary" {
		t.Fatalf("unexpected sources: %+v", result.Sources)
	}
}

func TestScanRequirementsSeparatesPipSyntaxFromVersions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "python", "requirements-pip-syntax"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("sources = %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
		t.Fatalf("analysis = %+v, diagnostics = %+v", source.Analysis, source.Diagnostics)
	}
	want := []DependencyReference{
		{Raw: "requests==2.31.0 --hash=sha256:aaa --hash sha256:bbb", Name: "requests", OriginKind: OriginRegistry, VersionConstraint: "==2.31.0", VERS: "vers:pypi/2.31.0", Attributes: map[string]string{"hashes": "sha256:aaa,sha256:bbb"}},
		{Raw: `fastapi[all]>=0.110; python_version >= "3.10" --hash=sha256:ccc`, Name: "fastapi", OriginKind: OriginRegistry, VersionConstraint: ">=0.110", VERS: "vers:pypi/>=0.110", Attributes: map[string]string{"extras": "all", "marker": `python_version >= "3.10"`, "hashes": "sha256:ccc"}},
		{Raw: "-e git+https://example.test/requests.git@v2.31.0#egg=requests", Name: "requests", OriginKind: OriginGit, Attributes: map[string]string{"editable": "true", "source_url": "git+https://example.test/requests.git", "source_ref": "v2.31.0"}},
		{Raw: "httpx @ https://example.test/httpx-0.27.0.zip#sha256=ddd", Name: "httpx", OriginKind: OriginURL, Attributes: map[string]string{"source_url": "https://example.test/httpx-0.27.0.zip#sha256=ddd"}},
		{Raw: `demo[cli] @ git+ssh://git@example.test/demo.git@release#subdirectory=python ; os_name == "posix"`, Name: "demo", OriginKind: OriginGit, Attributes: map[string]string{"extras": "cli", "source_url": "git+ssh://git@example.test/demo.git#subdirectory=python", "source_ref": "release", "marker": `os_name == "posix"`}},
		{Raw: "-e ../local-project", OriginKind: OriginPath, Attributes: map[string]string{"editable": "true", "source_path": "../local-project"}},
		{Raw: "./dist/demo-1.0.whl", OriginKind: OriginPath, Attributes: map[string]string{"source_path": "./dist/demo-1.0.whl"}},
		{Raw: "https://example.test/dist/archive.whl#sha256=eee", OriginKind: OriginURL, Attributes: map[string]string{"source_url": "https://example.test/dist/archive.whl#sha256=eee"}},
		{Raw: "urllib3<3", Name: "urllib3", OriginKind: OriginRegistry, VersionConstraint: "<3", VERS: "vers:pypi/<3"},
		{Raw: "urllib3<3", Name: "urllib3", OriginKind: OriginRegistry, VersionConstraint: "<3", VERS: "vers:pypi/<3"},
	}
	if len(source.Dependencies) != len(want) {
		t.Fatalf("dependencies = %+v, want %d references", source.Dependencies, len(want))
	}
	for i, expected := range want {
		got := source.Dependencies[i]
		if got.PackageType != "pypi" || got.Raw != expected.Raw || got.Name != expected.Name || got.VersionConstraint != expected.VersionConstraint || got.VERS != expected.VERS || got.OriginKind != expected.OriginKind || !maps.Equal(got.Attributes, expected.Attributes) {
			t.Errorf("dependency %d = %+v, want %+v", i, got, expected)
		}
	}
}

func TestScanRequirementsDiscardsPositionalOperandsAfterValidHashes(t *testing.T) {
	first := "sha256:" + strings.Repeat("12", 32)
	second := "sha512:" + strings.Repeat("Ab", 64)
	hash := "--hash=" + first
	const declaration = `example[cli]==1.2.3; python_version >= "3.10"`
	tail := hash + " other==2.0 --hash '" + second + "' extra # continued comment"
	continued := declaration + " \\\n    " + hash + " \\\n" +
		"other==2.0 \\\n    --hash '" + second + "' extra \\\n    # continued comment\n"
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), continued)
	mustWriteFile(t, filepath.Join(root, "requirements.lock"), pipCompileBanner+"\n"+continued)
	mustWriteFile(t, filepath.Join(root, "requirements"), continued)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil || len(result.Sources) != 1 {
		t.Fatalf("sources = %+v, error = %v", result.Sources, err)
	}
	source := result.Sources[0]
	if source.Path != "requirements.txt" || source.Detector != "python-requirements" ||
		source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) ||
		len(source.Dependencies) != 1 || len(source.Diagnostics) != 1 {
		t.Fatalf("source = %+v", source)
	}
	dep := source.Dependencies[0]
	if dep.Raw != declaration+" "+tail || dep.Name != "example" || dep.VersionConstraint != "==1.2.3" ||
		dep.VERS != "vers:pypi/1.2.3" || dep.OriginKind != OriginRegistry || !maps.Equal(dep.Attributes, map[string]string{
		"extras": "cli",
		"marker": `python_version >= "3.10"`,
		"hashes": first + "," + second,
	}) {
		t.Fatalf("dependency = %+v", dep)
	}
	diagnostic := source.Diagnostics[0]
	if diagnostic.Severity != DiagnosticWarning || diagnostic.Code != "ignored-python-requirement-operands" ||
		!strings.Contains(diagnostic.Message, `"other==2.0" "extra"`) {
		t.Fatalf("diagnostic = %+v", diagnostic)
	}
}

func TestScanRequirementsLegacySysPlatformMarker(t *testing.T) {
	cases := []struct {
		raw, name, constraint, vers, marker string
	}{
		{`demo-pin==1.5.1;sys.platform=='win32'`, "demo-pin", "==1.5.1", "vers:pypi/1.5.1", `sys.platform=='win32'`},
		{`demo-range >= 0.5.0, < 1 ; ('win32' == sys.platform or sys_platform == "linux")`, "demo-range", ">= 0.5.0, < 1", "vers:pypi/>=0.5.0|<1", `('win32' == sys.platform or sys_platform == "linux")`},
		{raw: `demo>=1; sys.version == 'win32'`},
		{raw: `demo>=1; sys.platform.extra == 'win32'`},
		{raw: `demo>=1; sysXplatform == 'win32'`},
		{raw: `demo>=1; sys.platform() == 'win32'`},
	}
	root := t.TempDir()
	var requirements strings.Builder
	for _, tc := range cases {
		requirements.WriteString(tc.raw + "\n")
	}
	mustWriteFile(t, filepath.Join(root, "requirements.txt"), requirements.String())
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 || len(result.Sources[0].Dependencies) != len(cases) {
		t.Fatalf("expected one source with %d dependencies, got %+v", len(cases), result.Sources)
	}
	for i, tc := range cases {
		got := result.Sources[0].Dependencies[i]
		if got.Raw != tc.raw || got.Name != tc.name || got.VersionConstraint != tc.constraint || got.VERS != tc.vers || got.Version != "" || got.Attributes["marker"] != tc.marker {
			t.Errorf("unexpected reference for %q: %+v", tc.raw, got)
		}
	}
}
