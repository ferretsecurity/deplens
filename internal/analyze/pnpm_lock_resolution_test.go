package analyze

import (
	"fmt"
	"testing"
)

func TestPNPMLockNormalizesImporterResolutions(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		specifier string
		want      DependencyReference
	}{
		{
			name: "peer context", version: "1.0.0(typescript@5.2.2)(react@18.2.0)", specifier: "^1.0.0",
			want: DependencyReference{Raw: "declared@1.0.0(typescript@5.2.2)(react@18.2.0)", Name: "declared", Version: "1.0.0", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "^1.0.0", "peer_context": "(typescript@5.2.2)(react@18.2.0)"}},
		},
		{
			name: "legacy peer context", version: "1.0.0_react@18.2.0",
			want: DependencyReference{Raw: "declared@1.0.0_react@18.2.0", Name: "declared", Version: "1.0.0", SourceGroup: "dependencies", Attributes: map[string]string{"peer_context": "_react@18.2.0"}},
		},
		{
			name: "nested peer context", version: "1.0.0(react-dom@18.2.0(react@18.2.0))",
			want: DependencyReference{Raw: "declared@1.0.0(react-dom@18.2.0(react@18.2.0))", Name: "declared", Version: "1.0.0", SourceGroup: "dependencies", Attributes: map[string]string{"peer_context": "(react-dom@18.2.0(react@18.2.0))"}},
		},
		{
			name: "alias", version: "react@18.2.0", specifier: "npm:react@^18",
			want: DependencyReference{Raw: "declared@react@18.2.0", Name: "react", Version: "18.2.0", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "npm:react@^18", "declared_name": "declared"}},
		},
		{
			name: "scoped alias and peer context", version: "@scope/real@2.3.4(react@18.2.0)", specifier: "npm:@scope/real@^2",
			want: DependencyReference{Raw: "declared@@scope/real@2.3.4(react@18.2.0)", Name: "@scope/real", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "npm:@scope/real@^2", "declared_name": "declared", "peer_context": "(react@18.2.0)"}},
		},
		{
			name: "alias specifier with bare version", version: "2.3.4", specifier: "npm:@scope/real@^2",
			want: DependencyReference{Raw: "declared@2.3.4", Name: "@scope/real", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "npm:@scope/real@^2", "declared_name": "declared"}},
		},
		{
			name: "alias with underscore name", version: "some_pkg@1.0.0",
			want: DependencyReference{Raw: "declared@some_pkg@1.0.0", Name: "some_pkg", Version: "1.0.0", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "declared"}},
		},
		{
			name: "v5 alias", version: "/react/18.2.0",
			want: DependencyReference{Raw: "declared@/react/18.2.0", Name: "react", Version: "18.2.0", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "declared"}},
		},
		{
			name: "v5 scoped alias and legacy peers", version: "/@scope/real/2.3.4_react@18.2.0",
			want: DependencyReference{Raw: "declared@/@scope/real/2.3.4_react@18.2.0", Name: "@scope/real", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "declared", "peer_context": "_react@18.2.0"}},
		},
		{
			name: "v5 alias with underscore name", version: "/some_pkg/1.0.0_peer@2.0.0",
			want: DependencyReference{Raw: "declared@/some_pkg/1.0.0_peer@2.0.0", Name: "some_pkg", Version: "1.0.0", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "declared", "peer_context": "_peer@2.0.0"}},
		},
		{
			name: "v6 alias", version: "/react@18.2.0",
			want: DependencyReference{Raw: "declared@/react@18.2.0", Name: "react", Version: "18.2.0", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "declared"}},
		},
		{
			name: "v6 scoped alias and peers", version: "/@scope/real@2.3.4(react@18.2.0)",
			want: DependencyReference{Raw: "declared@/@scope/real@2.3.4(react@18.2.0)", Name: "@scope/real", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "declared", "peer_context": "(react@18.2.0)"}},
		},
		{
			name: "link", version: "link:packages/local",
			want: DependencyReference{Raw: "declared@link:packages/local", Name: "declared", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "link", "path": "packages/local"}},
		},
		{
			name: "file", version: "file:../local.tgz", specifier: "file:../local.tgz",
			want: DependencyReference{Raw: "declared@file:../local.tgz", Name: "declared", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"specifier": "file:../local.tgz", "protocol": "file", "path": "../local.tgz"}},
		},
		{
			name: "path parentheses", version: "link:../local(test)_package",
			want: DependencyReference{Raw: "declared@link:../local(test)_package", Name: "declared", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "link", "path": "../local(test)_package"}},
		},
		{
			name: "workspace link", version: "link:packages/local", specifier: "workspace:*",
			want: DependencyReference{Raw: "declared@link:packages/local", Name: "declared", SourceGroup: "dependencies", OriginKind: OriginWorkspace, Attributes: map[string]string{"specifier": "workspace:*", "protocol": "link", "path": "packages/local"}},
		},
		{
			name: "hosted git locator", version: "github.com/org/repo_name/0123456789012345678901234567890123456789",
			want: DependencyReference{Raw: "declared@github.com/org/repo_name/0123456789012345678901234567890123456789", Name: "declared", Version: "github.com/org/repo_name/0123456789012345678901234567890123456789", SourceGroup: "dependencies"},
		},
		{
			name: "unrelated protocol", version: "git+ssh://git@github.com/org/repo.git#commit",
			want: DependencyReference{Raw: "declared@git+ssh://git@github.com/org/repo.git#commit", Name: "declared", Version: "git+ssh://git@github.com/org/repo.git#commit", SourceGroup: "dependencies"},
		},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := "lockfileVersion: '9.0'\nimporters:\n  .:\n    dependencies:\n      declared:\n        version: '" + test.version + "'\n"
			if test.specifier != "" {
				content += "        specifier: '" + test.specifier + "'\n"
			}
			result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
			if err != nil {
				t.Fatalf("Analyze failed: %v", err)
			}
			if !equalDependencies(result.Dependencies, []DependencyReference{test.want}) {
				t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, []DependencyReference{test.want})
			}
		})
	}
}

func TestPNPMLockDeduplicatesLegacyPackageIDs(t *testing.T) {
	tests := []struct {
		name      string
		version   string
		packageID string
	}{
		{name: "v5", version: "/@scope/real/2.3.4_react@18.2.0", packageID: "/@scope/real/2.3.4_react@18.2.0"},
		{name: "v6", version: "/@scope/real@2.3.4(react@18.2.0)", packageID: "/@scope/real@2.3.4(react@18.2.0)"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			schema, reactKey := "6.0", "/react@18.2.0"
			if test.name == "v5" {
				schema, reactKey = "5.4", "/react/18.2.0"
			}
			content := "lockfileVersion: '" + schema + "'\ndependencies:\n  alias: '" + test.version + "'\npackages:\n  '" + test.packageID + "': {}\n  '" + reactKey + "': {}\n"
			result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
			if err != nil {
				t.Fatalf("Analyze failed: %v", err)
			}
			want := []DependencyReference{
				{Raw: "alias@" + test.version, Name: "@scope/real", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "alias", "peer_context": "(react@18.2.0)"}},
				{Raw: "react@18.2.0", Name: "react", Version: "18.2.0"},
			}
			if test.name == "v5" {
				want[0].Attributes["peer_context"] = "_react@18.2.0"
			}
			if !equalDependencies(result.Dependencies, want) {
				t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
			}
		})
	}
}

func TestPNPMLockDeduplicatesOnlyTheSelectedNonRegistryStoreKey(t *testing.T) {
	const first = "https://archives.example.test/first.tgz"
	const second = "https://archives.example.test/second.tgz"
	const content = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      pkg: {version: 'https://archives.example.test/first.tgz(peer@2.0.0)'}
      registry-selected: {version: '1.2.3'}
packages:
  'pkg@1.2.3':
    resolution: {integrity: sha512-test}
  'pkg@https://archives.example.test/first.tgz':
    resolution: {tarball: 'https://archives.example.test/first.tgz'}
    version: 1.2.3
  'pkg@https://archives.example.test/second.tgz':
    resolution: {tarball: 'https://archives.example.test/second.tgz'}
    version: 1.2.3
  'registry-selected@1.2.3': {}
  'registry-selected@https://archives.example.test/first.tgz':
    resolution: {tarball: 'https://archives.example.test/first.tgz'}
    version: 1.2.3
`
	result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "pkg@" + first + "(peer@2.0.0)", Name: "pkg", Version: "1.2.3", SourceGroup: "dependencies", OriginKind: OriginURL, Attributes: map[string]string{"source_url": first, "peer_context": "(peer@2.0.0)"}},
		{Raw: "registry-selected@1.2.3", Name: "registry-selected", Version: "1.2.3", SourceGroup: "dependencies"},
		{Raw: "pkg@1.2.3", Name: "pkg", Version: "1.2.3"},
		{Raw: "pkg@" + second, Name: "pkg", Version: "1.2.3", OriginKind: OriginURL, Attributes: map[string]string{"source_url": second}},
		{Raw: "registry-selected@" + first, Name: "registry-selected", Version: "1.2.3", OriginKind: OriginURL, Attributes: map[string]string{"source_url": first}},
	}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
}

func TestPNPMLockRejectsConflictingNonRegistryMetadata(t *testing.T) {
	const git = "git+ssh://git@example.test/org/repo.git#abcdef"
	const archive = "https://example.test/first.tgz"
	tests := []struct {
		name       string
		locator    string
		resolution string
	}{
		{"git repository", git, "type: git, repo: 'ssh://git@example.test/org/other.git', commit: abcdef"},
		{"git repository port", "git+ssh://git@example.test:2222/org/repo.git#abcdef", "type: git, repo: 'git@example.test:2222/org/repo.git', commit: abcdef"},
		{"git HTTPS port", "git+https://git@example.test:8443/org/repo.git#abcdef", "type: git, repo: 'git@example.test:8443/org/repo.git', commit: abcdef"},
		{"git commit", git, "type: git, repo: 'ssh://git@example.test/org/repo.git', commit: fedcba"},
		{"git subdirectory", git + "&path:packages/first", "type: git, repo: 'ssh://git@example.test/org/repo.git', commit: abcdef, path: packages/second"},
		{"unrecorded git subdirectory", git + "&path:packages/first", "type: git, repo: 'ssh://git@example.test/org/repo.git', commit: abcdef"},
		{"missing git repository", git, "type: git, commit: abcdef"},
		{"file directory", "file:first", "type: directory, directory: second, tarball: 'file:first'"},
		{"file tarball", "file:first", "type: directory, directory: first, tarball: 'file:second'"},
		{"archive tarball", archive, "tarball: 'https://example.test/second.tgz'"},
		{"archive subdirectory", archive, "tarball: 'https://example.test/first.tgz', path: packages/first"},
		{"archive directory", archive, "tarball: 'https://example.test/first.tgz', directory: first"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			content := fmt.Sprintf(`lockfileVersion: '9.0'
packages:
  'pkg@%s':
    resolution: {%s}
    version: 1.2.3
`, test.locator, test.resolution)
			result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			for _, dep := range result.Dependencies {
				if dep.Version == "1.2.3" || dep.OriginKind != "" {
					t.Fatalf("conflicting metadata resolved a package: %+v", dep)
				}
			}
		})
	}
}

func TestPNPMLockDoesNotStripContextFromAnExactConflictingStoreKey(t *testing.T) {
	const content = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      pkg: {version: 'file:packages/pkg(test)'}
packages:
  'pkg@file:packages/pkg':
    resolution: {type: directory, directory: packages/pkg}
    version: 1.2.3
  'pkg@file:packages/pkg(test)':
    resolution: {type: directory, directory: packages/other}
    version: 2.0.0
`
	result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Dependencies) == 0 {
		t.Fatal("expected importer dependency")
	}
	want := DependencyReference{Raw: "pkg@file:packages/pkg(test)", Name: "pkg", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "file", "path": "packages/pkg(test)"}}
	if !equalDependencies(result.Dependencies[:1], []DependencyReference{want}) {
		t.Fatalf("unexpected importer dependency: got %+v want %+v", result.Dependencies[0], want)
	}
}
