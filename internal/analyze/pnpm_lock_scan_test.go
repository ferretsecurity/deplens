package analyze

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"
)

func TestScanPNPMLockDocumentStream(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name    string
		content string
		want    []DependencyReference
	}{
		{
			name: "each document keeps its importer and package schema",
			content: `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      react: 18.3.1
dependencies:
  ignored: 1.0.0
packages:
  react@18.3.1: {}
  helper@1.0.0: {}
---
lockfileVersion: '5.4'
dependencies:
  vite: 6.0.0
packages:
  /helper/1.0.0: {}
  /legacy/2.0.0: {}
---
dependencies:
  unversioned: 1.0.0
`,
			want: []DependencyReference{
				{PackageType: "npm", Raw: "react@18.3.1", Name: "react", Version: "18.3.1", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "helper@1.0.0", Name: "helper", Version: "1.0.0"},
				{PackageType: "npm", Raw: "vite@6.0.0", Name: "vite", Version: "6.0.0", SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "legacy@2.0.0", Name: "legacy", Version: "2.0.0"},
			},
		},
		{
			name: "recognizes a later document",
			content: `unrelated: true
---
lockfileVersion: '9.0'
dependencies:
  react: 18.3.1
`,
			want: []DependencyReference{
				{PackageType: "npm", Raw: "react@18.3.1", Name: "react", Version: "18.3.1", SourceGroup: "dependencies"},
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pnpm-lock.yaml"), tc.content)
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			source := mustFindPNPMLockSource(t, result)
			if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
				t.Fatalf("unexpected analysis: %+v", source)
			}
			if !equalDependencies(source.Dependencies, tc.want) {
				t.Fatalf("unexpected dependencies: got %+v want %+v", source.Dependencies, tc.want)
			}
		})
	}
}

func TestScanPNPMLockMalformedLaterDocument(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, tail := range []string{"dependencies: [\n", "dependencies: [unexpected]\n"} {
		t.Run(tail, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pnpm-lock.yaml"), "lockfileVersion: '9.0'\ndependencies:\n  react: 18.3.1\n---\n"+tail)
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			source := mustFindPNPMLockSource(t, result)
			if source.Analysis != (SourceAnalysis{Presence: PresenceUnknown, Extraction: ExtractionFailed}) || len(source.Dependencies) != 0 {
				t.Fatalf("expected failed extraction without partial dependencies, got %+v", source)
			}
			if len(source.Diagnostics) != 1 || !strings.Contains(source.Diagnostics[0].Message, "parse yaml file") {
				t.Fatalf("expected YAML parse diagnostic, got %+v", source.Diagnostics)
			}
		})
	}
}

func TestScanPNPMLockExtractsDependencies(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	result, err := Scan(filepath.Join("..", "..", "testdata", "sample-monorepo", "frontend"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	var pnpmLock *DependencySourceResult
	for i := range result.Sources {
		if result.Sources[i].Detector == DetectorID("js-pnpm-lock") && result.Sources[i].Path == "pnpm-lock.yaml" {
			pnpmLock = &result.Sources[i]
			break
		}
	}
	if pnpmLock == nil {
		t.Fatalf("expected js-pnpm-lock dependency source, got %+v", result.Sources)
	}
	if pnpmLock.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", pnpmLock.Analysis)
	}

	want := []DependencyReference{
		{PackageType: PackageType("npm"), Raw: "react@18.3.1", Name: "react", Version: "18.3.1", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "^18.3.1"}},
		{PackageType: PackageType("npm"), Raw: "@types/node@20.12.7", Name: "@types/node", Version: "20.12.7", SourceGroup: "devDependencies", Attributes: map[string]string{"specifier": "^20.12.7"}},
	}
	if !equalDependencies(pnpmLock.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", pnpmLock.Dependencies, want)
	}
}

func TestScanPNPMLockWithTransitiveInPackagesFixture(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-lock-with-transitive"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	pnpmLock := mustFindPNPMLockSource(t, result)
	if pnpmLock.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", pnpmLock.Analysis)
	}
	want := []DependencyReference{
		{PackageType: PackageType("npm"), Raw: "react@18.3.1", Name: "react", Version: "18.3.1", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "^18.3.1"}},
		{PackageType: PackageType("npm"), Raw: "loose-envify@1.4.0", Name: "loose-envify", Version: "1.4.0"},
	}
	if !equalDependencies(pnpmLock.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", pnpmLock.Dependencies, want)
	}
}

func TestScanPNPMLockNormalizesEcosystemSyntax(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-lock-ecosystem-syntax"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}
	pnpmLock := mustFindPNPMLockSource(t, result)
	if pnpmLock.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("unexpected analysis: %+v", pnpmLock.Analysis)
	}
	want := []DependencyReference{
		{PackageType: "npm", Raw: "alias@react@18.2.0", Name: "react", Version: "18.2.0", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "npm:react@^18", "declared_name": "alias"}},
		{PackageType: "npm", Raw: "local@link:packages/local", Name: "local", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "link", "path": "packages/local"}},
		{PackageType: "npm", Raw: "peer@1.0.0(typescript@5.2.2)", Name: "peer", Version: "1.0.0", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "^1.0.0", "peer_context": "(typescript@5.2.2)"}},
		{PackageType: "npm", Raw: "scoped-alias@@scope/real@2.3.4(react@18.2.0)", Name: "@scope/real", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "scoped-alias", "peer_context": "(react@18.2.0)"}},
		{PackageType: "npm", Raw: "workspace-local@link:packages/workspace-local", Name: "workspace-local", SourceGroup: "dependencies", OriginKind: OriginWorkspace, Attributes: map[string]string{"specifier": "workspace:*", "protocol": "link", "path": "packages/workspace-local"}},
		{PackageType: "npm", Raw: "alias-again@react@18.2.0", Name: "react", Version: "18.2.0", SourceGroup: "devDependencies", Attributes: map[string]string{"declared_name": "alias-again"}},
		{PackageType: "npm", Raw: "peer@1.0.0(typescript@5.3.3)", Name: "peer", Version: "1.0.0", SourceGroup: "devDependencies", Attributes: map[string]string{"peer_context": "(typescript@5.3.3)"}},
		{PackageType: "npm", Raw: "local-file@file:../local.tgz", Name: "local-file", SourceGroup: "optionalDependencies", OriginKind: OriginPath, Attributes: map[string]string{"specifier": "file:../local.tgz", "protocol": "file", "path": "../local.tgz"}},
		{PackageType: "npm", Raw: "helper@1.2.3", Name: "helper", Version: "1.2.3"},
	}
	if !equalDependencies(pnpmLock.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", pnpmLock.Dependencies, want)
	}
	if len(pnpmLock.Diagnostics) != 0 {
		t.Fatalf("expected no diagnostics, got %+v", pnpmLock.Diagnostics)
	}
}

func TestScanPNPMLockV6PackageKeys(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-lock-v6-package-keys"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := mustFindPNPMLockSource(t, result)
	if source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
		t.Fatalf("unexpected analysis: %+v", source)
	}
	want := []DependencyReference{
		{PackageType: "npm", Raw: "react@18.2.0", Name: "react", Version: "18.2.0", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "^18.2.0"}},
		{PackageType: "npm", Raw: "@docsearch/react@3.5.2", Name: "@docsearch/react", Version: "3.5.2"},
		{PackageType: "npm", Raw: "loose-envify@1.4.0", Name: "loose-envify", Version: "1.4.0"},
		{PackageType: "npm", Raw: "react-dom@18.2.0", Name: "react-dom", Version: "18.2.0"},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", source.Dependencies, want)
	}
}

func TestScanPNPMLockRegistryQualifiedPackageKeys(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	tests := []struct {
		schema     string
		separator  string
		peer       string
		secondPeer string
	}{
		{schema: "5.3", separator: "/", peer: "_react@18.2.0", secondPeer: "_react@18.3.1"},
		{schema: "6.0", separator: "@", peer: "(react@18.2.0)", secondPeer: "(react@18.3.1)"},
	}
	for _, test := range tests {
		t.Run(test.schema, func(t *testing.T) {
			alias := "mirror.example.org:4873/@scope/real_pkg" + test.separator + "2.3.4"
			helper := "another.example.org/helper" + test.separator + "1.2.3-beta.1+build"
			unmatched := "another.example.org/other" + test.separator + "1.2.3"
			aliasDeclaration := fmt.Sprintf("  alias: '%s'", alias+test.peer)
			aliasAttributes := map[string]string{
				"declared_name": "alias",
				"peer_context":  test.peer,
				"registry":      "mirror.example.org:4873",
			}
			if test.schema == "6.0" {
				aliasDeclaration = fmt.Sprintf("  alias:\n    specifier: 'npm:@scope/real_pkg@^2'\n    version: '%s'", alias+test.peer)
				aliasAttributes["specifier"] = "npm:@scope/real_pkg@^2"
			}
			content := fmt.Sprintf(`lockfileVersion: '%s'
dependencies:
%s
  unmatched: '%s'
packages:
  '%s':
    name: '@scope/real_pkg'
    version: 2.3.4
  '%s':
    name: '@scope/real_pkg'
    version: 2.3.4
  '%s':
    name: helper
    version: 1.2.3-beta.1+build
  '%s':
    name: helper
    version: 1.2.3-beta.1+build
`, test.schema, aliasDeclaration, unmatched, alias+test.peer, alias+test.secondPeer, helper, helper+test.peer)
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "pnpm-lock.yaml"), content)
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			source := mustFindPNPMLockSource(t, result)
			want := []DependencyReference{
				{PackageType: "npm", Raw: "alias@" + alias + test.peer, Name: "@scope/real_pkg", Version: "2.3.4", SourceGroup: "dependencies", OriginKind: OriginRegistry, Attributes: aliasAttributes},
				{PackageType: "npm", Raw: "unmatched@" + unmatched, Name: "unmatched", Version: unmatched, SourceGroup: "dependencies"},
				{PackageType: "npm", Raw: "helper@1.2.3-beta.1+build", Name: "helper", Version: "1.2.3-beta.1+build", OriginKind: OriginRegistry, Attributes: map[string]string{"registry": "another.example.org"}},
			}
			if !equalDependencies(source.Dependencies, want) {
				t.Fatalf("unexpected dependencies: got %+v want %+v", source.Dependencies, want)
			}
		})
	}
}

func TestScanPNPMLockNonRegistryResolutions(t *testing.T) {
	const git = "git+ssh://git@example.test/org/repo.git#abcdef"
	const archive = "https://token@tarballs.example.test/tool-3.1.0.tgz"
	const registryTarball = "https://registry.npmjs.org/@scope/real/-/real-1.0.0.tgz"
	content := fmt.Sprintf(`lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      alias:
        specifier: git+ssh://git@example.test/org/repo.git#main
        version: '@scope/real@%s(peer@2.0.0(nested@1.0.0))'
      local:
        specifier: workspace:*
        version: 'file:packages/local(test)(peer@2.0.0)'
      tarball-alias:
        specifier: '%s'
        version: '%s'
packages:
  '@scope/real@%s':
    resolution: {type: git, repo: 'ssh://git@example.test/org/repo.git', commit: abcdef}
    version: 1.2.3-beta.1+build
  '@scope/real@2.0.0': {}
  'local@file:packages/local(test)':
    resolution: {type: directory, directory: 'packages/local(test)'}
    version: 1.0.0
  'tarball-alias@%s':
    resolution: {tarball: '%s'}
    version: 1.0.0
  'tool@%s':
    resolution: {tarball: '%s'}
    version: 3.1.0
`, git, registryTarball, registryTarball, git, registryTarball, registryTarball, archive, archive)
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "pnpm-lock.yaml"), content)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := mustFindPNPMLockSource(t, result)
	want := []DependencyReference{
		{PackageType: "npm", Raw: "alias@@scope/real@" + git + "(peer@2.0.0(nested@1.0.0))", Name: "@scope/real", Version: "1.2.3-beta.1+build", SourceGroup: "dependencies", OriginKind: OriginGit,
			Attributes: map[string]string{"source_url": git, "declared_name": "alias", "peer_context": "(peer@2.0.0(nested@1.0.0))", "specifier": "git+ssh://git@example.test/org/repo.git#main"}},
		{PackageType: "npm", Raw: "local@file:packages/local(test)(peer@2.0.0)", Name: "local", Version: "1.0.0", SourceGroup: "dependencies", OriginKind: OriginWorkspace,
			Attributes: map[string]string{"protocol": "file", "path": "packages/local(test)", "peer_context": "(peer@2.0.0)", "specifier": "workspace:*"}},
		{PackageType: "npm", Raw: "tarball-alias@" + registryTarball, Name: "tarball-alias", Version: "1.0.0", SourceGroup: "dependencies", OriginKind: OriginURL,
			Attributes: map[string]string{"source_url": registryTarball, "specifier": registryTarball}},
		{PackageType: "npm", Raw: "@scope/real@2.0.0", Name: "@scope/real", Version: "2.0.0"},
		{PackageType: "npm", Raw: "tool@" + archive, Name: "tool", Version: "3.1.0", OriginKind: OriginURL, Attributes: map[string]string{"source_url": archive}},
	}
	if !equalDependencies(source.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", source.Dependencies, want)
	}
}

func TestPNPMLockLegacyNonRegistryResolutions(t *testing.T) {
	const hosted = "github.com/org/project/abcdef"
	const tarball = "https://codeload.github.com/org/project/tar.gz/abcdef"
	const archive = "https://archives.example.test/archive.tgz"
	for _, schema := range []string{"5.1", "6.0"} {
		t.Run(schema, func(t *testing.T) {
			content := fmt.Sprintf(`lockfileVersion: '%s'
dependencies:
  alias: '%s'
  local: file:projects/local.tgz
packages:
  '%s':
    resolution: {tarball: '%s'}
    name: '@scope/real'
    version: 1.2.3
  file:projects/local.tgz:
    resolution: {tarball: 'file:projects/local.tgz'}
    name: local
    version: 0.0.0
  '@archives.example.test/archive.tgz':
    resolution: {tarball: '%s'}
    name: tool
    version: 2.0.0
`, schema, hosted, hosted, tarball, archive)
			result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			want := []DependencyReference{
				{Raw: "alias@" + hosted, Name: "@scope/real", Version: "1.2.3", SourceGroup: "dependencies", OriginKind: OriginGit, Attributes: map[string]string{"source_url": tarball, "declared_name": "alias"}},
				{Raw: "local@file:projects/local.tgz", Name: "local", Version: "0.0.0", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "file", "path": "projects/local.tgz"}},
				{Raw: "@archives.example.test/archive.tgz", Name: "tool", Version: "2.0.0", OriginKind: OriginURL, Attributes: map[string]string{"source_url": archive}},
			}
			if !equalDependencies(result.Dependencies, want) {
				t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
			}
		})
	}
}

func TestPNPMLockNonRegistryVersionRequiresPackageEvidence(t *testing.T) {
	const content = `lockfileVersion: '9.0'
importers:
  .:
    dependencies:
      local: {version: 'link:local'}
      node: {version: 'runtime:22.0.0'}
packages:
  'node@runtime:22.0.0':
    resolution: {type: variations}
    version: 22.0.0
  'plain@1.0.0':
    resolution: {integrity: sha512-test}
    version: 9.9.9
  'range@https://example.test/range-1.2.3.tgz':
    resolution: {tarball: 'https://example.test/range-1.2.3.tgz'}
    version: ^1.2.3
  'unrelated@https://example.test/package.tgz':
    resolution: {tarball: 'https://example.test/other.tgz'}
    version: 2.0.0
patchedDependencies:
  ghost@1.0.0: deadbeef
snapshots:
  missing@2.0.0: {}
`
	result, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "local@link:local", Name: "local", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "link", "path": "local"}},
		{Raw: "node@runtime:22.0.0", Name: "node", Version: "runtime:22.0.0", SourceGroup: "dependencies"},
		{Raw: "plain@1.0.0", Name: "plain", Version: "1.0.0"},
		{Raw: "range@https://example.test/range-1.2.3.tgz", Name: "range", Version: "https://example.test/range-1.2.3.tgz"},
		{Raw: "unrelated@https://example.test/package.tgz", Name: "unrelated", Version: "https://example.test/package.tgz"},
	}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", result.Dependencies, want)
	}
}

func TestScanPNPMLockExtractsTopLevelDependenciesForOlderLocks(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-lock-v5-top-level"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	pnpmLock := mustFindPNPMLockSource(t, result)
	if pnpmLock.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", pnpmLock.Analysis)
	}

	want := []DependencyReference{
		{PackageType: PackageType("npm"), Raw: "react@18.3.1", Name: "react", Version: "18.3.1", SourceGroup: "dependencies"},
		{PackageType: PackageType("npm"), Raw: "@types/node@20.12.7", Name: "@types/node", Version: "20.12.7", SourceGroup: "devDependencies"},
		{PackageType: PackageType("npm"), Raw: "fsevents@2.3.3", Name: "fsevents", Version: "2.3.3", SourceGroup: "optionalDependencies"},
	}
	if !equalDependencies(pnpmLock.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", pnpmLock.Dependencies, want)
	}
}

func TestScanPNPMLockWorkspaceExtractsOnlyRootImporterDependencies(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-lock-workspace-root-only"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	pnpmLock := mustFindPNPMLockSource(t, result)
	if pnpmLock.Analysis.Presence != PresencePresent {
		t.Fatalf("expected presence=present, got %+v", pnpmLock.Analysis)
	}

	want := []DependencyReference{
		{PackageType: PackageType("npm"), Raw: "react@18.3.1", Name: "react", Version: "18.3.1", SourceGroup: "dependencies"},
		{PackageType: PackageType("npm"), Raw: "@types/node@20.12.7", Name: "@types/node", Version: "20.12.7", SourceGroup: "devDependencies"},
	}
	if !equalDependencies(pnpmLock.Dependencies, want) {
		t.Fatalf("unexpected dependencies: got %+v want %+v", pnpmLock.Dependencies, want)
	}
}

func TestScanPNPMLockWorkspaceWithoutRootDependenciesIsConclusiveEmpty(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)

	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "pnpm-lock-workspace-empty-root"), nil, ruleset)
	if err != nil {
		t.Fatalf("Scan failed: %v", err)
	}

	pnpmLock := mustFindPNPMLockSource(t, result)
	if pnpmLock.Dependencies != nil {
		t.Fatalf("expected no dependencies, got %+v", pnpmLock.Dependencies)
	}
	if pnpmLock.Analysis.Presence != PresenceAbsent {
		t.Fatalf("expected presence=absent, got %+v", pnpmLock.Analysis)
	}
}

func mustFindPNPMLockSource(t *testing.T, result ScanResult) *DependencySourceResult {
	t.Helper()

	for i := range result.Sources {
		if result.Sources[i].Detector == DetectorID("js-pnpm-lock") && result.Sources[i].Path == "pnpm-lock.yaml" {
			return &result.Sources[i]
		}
	}

	t.Fatalf("expected js-pnpm-lock dependency source, got %+v", result.Sources)
	return nil
}
