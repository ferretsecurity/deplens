package analyze

import "testing"

func TestPNPMLockV13ProjectDependencies(t *testing.T) {
	content := `lockfileVersion: '13.0'
projects:
  .:
    dependencies:
      exact: 1.2.3
      ranged: {specifier: ^2.0.0, version: 2.3.4}
      alias: 'npm:@scope/target@3.4.5'
    devDependencies:
      node: runtime:26.15.0
    optionalDependencies:
      opt: {specifier: ~4.0.0, version: 4.0.1, optional: true}
  packages/member:
    dependencies:
      member-only: 9.9.9
packages:
  exact@1.2.3: {}
  ranged@2.3.4: {}
  '@scope/target@3.4.5': {}
  node@runtime:26.15.0: {}
  opt@4.0.1: {}
  transitive@5.6.7: {}
`
	want := []DependencyReference{
		{Raw: "alias@@scope/target@3.4.5", Name: "@scope/target", Version: "3.4.5", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "npm:@scope/target@3.4.5", "declared_name": "alias"}},
		{Raw: "exact@1.2.3", Name: "exact", Version: "1.2.3", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "1.2.3"}},
		{Raw: "ranged@2.3.4", Name: "ranged", Version: "2.3.4", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "^2.0.0"}},
		{Raw: "node@runtime:26.15.0", Name: "node", Version: "runtime:26.15.0", SourceGroup: "devDependencies", Attributes: map[string]string{"specifier": "runtime:26.15.0"}},
		{Raw: "opt@4.0.1", Name: "opt", Version: "4.0.1", SourceGroup: "optionalDependencies", Attributes: map[string]string{"specifier": "~4.0.0", "optional": "true"}},
		{Raw: "transitive@5.6.7", Name: "transitive", Version: "5.6.7"},
	}
	assertPNPMLockV13Dependencies(t, content, want)
}

func TestPNPMLockV13CatalogsAndPeerBindings(t *testing.T) {
	content := `lockfileVersion: '13.0'
settings:
  catalogs:
    default:
      exact: 1.2.3
      alias: 'npm:@scope/target@3.4.5'
      mapped-alias: {specifier: 'npm:real@^4', version: 4.2.0}
      peer: {specifier: ^5.0.0, version: 5.2.1}
      unused: 99.0.0
    legacy:
      named: {specifier: ^6.0.0, version: 6.3.2}
projects:
  .:
    dependencies:
      exact: 'catalog:'
      alias: 'catalog:default'
      mapped-alias: 'catalog:'
      named: 'catalog:legacy'
      peer:
        specifier: 'catalog:'
        optional: true
        with:
          typescript: 6.0.3
          vite:
            version: '@scope/vite@8.0.0'
            with:
              typescript: 6.0.3
packages:
  exact@1.2.3: {}
  '@scope/target@3.4.5': {}
  real@4.2.0: {}
  named@6.3.2: {}
  peer@5.2.1: {}
`
	want := []DependencyReference{
		{Raw: "alias@@scope/target@3.4.5", Name: "@scope/target", Version: "3.4.5", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "catalog:default", "catalog_name": "default", "catalog_specifier": "npm:@scope/target@3.4.5", "declared_name": "alias"}},
		{Raw: "exact@1.2.3", Name: "exact", Version: "1.2.3", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "catalog:", "catalog_name": "default", "catalog_specifier": "1.2.3"}},
		{Raw: "mapped-alias@real@4.2.0", Name: "real", Version: "4.2.0", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "catalog:", "catalog_name": "default", "catalog_specifier": "npm:real@^4", "declared_name": "mapped-alias"}},
		{Raw: "named@6.3.2", Name: "named", Version: "6.3.2", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "catalog:legacy", "catalog_name": "legacy", "catalog_specifier": "^6.0.0"}},
		{Raw: "peer@5.2.1", Name: "peer", Version: "5.2.1", SourceGroup: "dependencies", Attributes: map[string]string{"specifier": "catalog:", "catalog_name": "default", "catalog_specifier": "^5.0.0", "optional": "true", "peer_context": `{"typescript":"6.0.3","vite":{"version":"@scope/vite@8.0.0","with":{"typescript":"6.0.3"}}}`}},
	}
	assertPNPMLockV13Dependencies(t, content, want)
}

func TestPNPMLockV13LocalDependencies(t *testing.T) {
	for _, injected := range []bool{false, true} {
		name := "linked"
		project := "    name: '@test/lib'\n"
		store := ""
		protocol, targetPath := "link", "packages/lib"
		if injected {
			name, project = "injected", "    {}\n"
			store = "  '@test/lib@file:packages/lib': {}\n"
			protocol = "file"
		}
		t.Run(name, func(t *testing.T) {
			content := `lockfileVersion: '13.0'
projects:
  .:
    dependencies:
      '@test/lib': workspace:*
      alias: workspace:@test/lib@*
      external: file:external
      linked: link:external(test)_name
  packages/lib:
` + project + `packages:
  external@file:external: {}
` + store
			want := []DependencyReference{
				{Raw: "@test/lib@" + protocol + ":" + targetPath, Name: "@test/lib", SourceGroup: "dependencies", OriginKind: OriginWorkspace, Attributes: map[string]string{"specifier": "workspace:*", "protocol": protocol, "path": targetPath}},
				{Raw: "alias@" + protocol + ":" + targetPath, Name: "@test/lib", SourceGroup: "dependencies", OriginKind: OriginWorkspace, Attributes: map[string]string{"specifier": "workspace:@test/lib@*", "protocol": protocol, "path": targetPath, "declared_name": "alias"}},
				{Raw: "external@file:external", Name: "external", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"specifier": "file:external", "protocol": "file", "path": "external"}},
				{Raw: "linked@link:external(test)_name", Name: "linked", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"specifier": "link:external(test)_name", "protocol": "link", "path": "external(test)_name"}},
			}
			assertPNPMLockV13Dependencies(t, content, want)
		})
	}
}

func TestPNPMLockV13DoesNotInventSelectedVersions(t *testing.T) {
	content := `lockfileVersion: '13.0'
projects:
  .:
    dependencies:
      range: ^1.0.0
      tag: latest
      major: '1'
      minor: '1.2'
      alias: npm:target@^1
      catalog: 'catalog:missing'
      local: workspace:*
`
	want := []DependencyReference{
		{Raw: "alias@npm:target@^1", Name: "alias", SourceGroup: "dependencies", VersionConstraint: "npm:target@^1", Attributes: map[string]string{"specifier": "npm:target@^1"}},
		{Raw: "catalog@catalog:missing", Name: "catalog", SourceGroup: "dependencies", VersionConstraint: "catalog:missing", Attributes: map[string]string{"specifier": "catalog:missing", "catalog_name": "missing"}},
		{Raw: "local@workspace:*", Name: "local", SourceGroup: "dependencies", VersionConstraint: "workspace:*", OriginKind: OriginWorkspace, Attributes: map[string]string{"specifier": "workspace:*"}},
		{Raw: "major@1", Name: "major", SourceGroup: "dependencies", VersionConstraint: "1", Attributes: map[string]string{"specifier": "1"}},
		{Raw: "minor@1.2", Name: "minor", SourceGroup: "dependencies", VersionConstraint: "1.2", Attributes: map[string]string{"specifier": "1.2"}},
		{Raw: "range@^1.0.0", Name: "range", SourceGroup: "dependencies", VersionConstraint: "^1.0.0", Attributes: map[string]string{"specifier": "^1.0.0"}},
		{Raw: "tag@latest", Name: "tag", SourceGroup: "dependencies", VersionConstraint: "latest", Attributes: map[string]string{"specifier": "latest"}},
	}
	assertPNPMLockV13Dependencies(t, content, want)
}

func TestPNPMLockV13FileStorePaths(t *testing.T) {
	content := `lockfileVersion: '13.0'
projects:
  .:
    dependencies:
      direct: file:external(test)_name
      alias: {specifier: workspace:real@*, version: 'real@file:packages/real'}
packages:
  direct@file:external(test)_name: {}
  real@file:packages/real: {}
  transitive@file:packages/transitive(test)_name: {}
`
	want := []DependencyReference{
		{Raw: "alias@real@file:packages/real", Name: "real", SourceGroup: "dependencies", OriginKind: OriginWorkspace, Attributes: map[string]string{"specifier": "workspace:real@*", "declared_name": "alias", "protocol": "file", "path": "packages/real"}},
		{Raw: "direct@file:external(test)_name", Name: "direct", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"specifier": "file:external(test)_name", "protocol": "file", "path": "external(test)_name"}},
		{Raw: "transitive@file:packages/transitive(test)_name", Name: "transitive", OriginKind: OriginPath, Attributes: map[string]string{"protocol": "file", "path": "packages/transitive(test)_name"}},
	}
	assertPNPMLockV13Dependencies(t, content, want)
}

func TestPNPMLockV13LinkOnlyAndMixedDocuments(t *testing.T) {
	for _, prefix := range []string{"", "lockfileVersion: '9.0'\npackages:\n  transitive@1.0.0: {}\n---\n"} {
		content := prefix + `lockfileVersion: '13.0'
projects:
  .:
    dependencies:
      local: link:../local
`
		want := []DependencyReference{}
		if prefix != "" {
			want = append(want, DependencyReference{Raw: "transitive@1.0.0", Name: "transitive", Version: "1.0.0"})
		}
		want = append(want, DependencyReference{Raw: "local@link:../local", Name: "local", SourceGroup: "dependencies", OriginKind: OriginPath, Attributes: map[string]string{"specifier": "link:../local", "protocol": "link", "path": "../local"}})
		assertPNPMLockV13Dependencies(t, content, want)
	}
}

func assertPNPMLockV13Dependencies(t *testing.T, content string, want []DependencyReference) {
	t.Helper()
	got, err := (pnpmLockParser{}).Analyze("pnpm-lock.yaml", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	if !got.Recognized || got.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(got.Diagnostics) != 0 {
		t.Fatalf("unexpected analysis: %+v", got)
	}
	if !equalDependencies(got.Dependencies, want) {
		t.Fatalf("unexpected dependencies:\ngot  %+v\nwant %+v", got.Dependencies, want)
	}
}
