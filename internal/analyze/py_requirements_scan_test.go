package analyze

import (
	"maps"
	"path/filepath"
	"strings"
	"testing"
)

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
		{Raw: "requests==2.31.0   --hash=sha256:aaa   --hash sha256:bbb", Name: "requests", OriginKind: OriginRegistry, VersionConstraint: "==2.31.0", VERS: "vers:pypi/2.31.0", Attributes: map[string]string{"hashes": "sha256:aaa,sha256:bbb"}},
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
