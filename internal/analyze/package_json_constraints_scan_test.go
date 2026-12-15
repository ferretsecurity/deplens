package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanJavaScriptConstraintsDoNotRequireLockfile(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "constraints"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "package.json")
	if len(s.Dependencies) != 9 || s.Analysis.Extraction != ExtractionComplete || !s.constraintsOnly {
		t.Fatalf("%+v", s)
	}
	for _, dep := range s.Dependencies {
		if dep.Relationship != RelationshipInconclusive {
			t.Fatalf("%+v", dep)
		}
		switch dep.Name {
		case "node", "pnpm", "atom", "parcel", "bb", "azdata", "kitten":
			if dep.PackageType != "generic" || dep.SourceGroup != "engines" || dep.OriginKind != "" {
				t.Fatalf("%+v", dep)
			}
		case "@demo/core", "bar":
			if dep.PackageType != "npm" || dep.Attributes["selector"] == "" || dep.OriginKind != OriginRegistry {
				t.Fatalf("%+v", dep)
			}
		default:
			t.Fatalf("unexpected dependency: %+v", dep)
		}
	}
	if len(findingsForCheck(result.Findings, "javascript-npm-lockfile-missing")) != 0 {
		t.Fatal(result.Findings)
	}
}

func TestScanManagerPinWithoutInstallDeclarations(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"packageManager":"npm@11.2.0"}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "package.json")
	if len(s.Dependencies) != 1 || s.Dependencies[0].SourceGroup != "packageManager" || !s.constraintsOnly || len(findingsForCheck(result.Findings, "javascript-npm-lockfile-missing")) != 0 {
		t.Fatalf("%+v %+v", s, result.Findings)
	}
}

func TestScanDevelopmentToolsWithoutInstallDeclarations(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"volta":{"node":"22.14.0","extends":"../tools.json"},"devEngines":{"packageManager":[{"name":"npm","version":">=10"}]}}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "package.json")
	if len(s.Dependencies) != 2 || !s.constraintsOnly || len(findingsForCheck(result.Findings, "javascript-npm-lockfile-missing")) != 0 {
		t.Fatalf("%+v %+v", s, result.Findings)
	}
	if d := dependencyByName(t, s.Dependencies, "node"); d.Raw != "node@22.14.0" || d.VersionConstraint != "22.14.0" {
		t.Fatalf("%+v", d)
	}
}

func TestScanEngineRedirectPreservesManagerPin(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"engines":{"npm":"please-use-pnpm"},"packageManager":"pnpm@10.0.1"}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	deps := sourceForPath(t, result, "package.json").Dependencies
	if len(deps) != 1 || deps[0].Name != "pnpm" || deps[0].SourceGroup != "packageManager" || deps[0].VersionConstraint != "10.0.1" {
		t.Fatalf("%+v", deps)
	}
}

func TestScanYarnPatchedResolutions(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "yarn-patches"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "package.json")
	if len(s.Dependencies) != 4 || !s.constraintsOnly || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
	}
	if widget := dependencyByName(t, s.Dependencies, "widget"); widget.VersionConstraint != "^2.0.0" || widget.OriginKind != OriginRegistry {
		t.Errorf("%+v", widget)
	}
	core := dependencyByName(t, s.Dependencies, "@demo/core")
	if core.Attributes["selector"] != "parent/@demo/core@npm:1.2.3" || core.VersionConstraint != "1.2.3" || core.SourceGroup != "resolutions" || core.Relationship != RelationshipInconclusive {
		t.Errorf("%+v", core)
	}
	local := dependencyByName(t, s.Dependencies, "local")
	if local.OriginKind != OriginPath || local.Attributes["path"] != "vendor/local.tgz" || local.Attributes["protocol"] != "file" || local.VersionConstraint != "" {
		t.Errorf("%+v", local)
	}
	if plain := dependencyByName(t, s.Dependencies, "plain"); plain.VersionConstraint != "2.0.0" {
		t.Errorf("%+v", plain)
	}
}

func TestScanLocalJavaScriptReplacements(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "local-replacements"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		file, name, group, selector, protocol, path, version string
		origin                                               OriginKind
	}{
		{"package.json", "@team/widget", "resolutions", "parent/@team/widget", "portal", "../widget", "", OriginPath},
		{"package.json", "utility", "resolutions", "", "", "", "*", OriginWorkspace},
		{"package.json", "child", "pnpm.overrides", "", "link", "./shim", "", OriginPath},
		{"pnpm-workspace.yaml", "child", "overrides", "parent@2>child", "link", "vendor/child", "", OriginPath},
		{"pnpm-workspace.yaml", "@team/core", "overrides", "", "workspace", "../core", "", OriginWorkspace},
		{"pnpm-workspace.yaml", "library", "overrides", "", "", "", "^1.2.0", OriginWorkspace},
	} {
		s := sourceForPath(t, result, tc.file)
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.SourceGroup != tc.group || d.OriginKind != tc.origin || d.Relationship != RelationshipInconclusive || d.VersionConstraint != tc.version || d.Version != "" || d.Attributes["selector"] != tc.selector || d.Attributes["protocol"] != tc.protocol || d.Attributes["path"] != tc.path {
			t.Errorf("%s: %+v", tc.file, d)
		}
	}
}

func TestScanPNPMReplacementCatalogs(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "javascript", "catalog-replacements"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"package.json", "pnpm-workspace.yaml"} {
		s := sourceForPath(t, result, path)
		if len(s.Dependencies) != 1 || s.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("%+v", s)
		}
		d := s.Dependencies[0]
		if d.Attributes["catalog_source"] != "pnpm-workspace.yaml" || d.Relationship != RelationshipInconclusive || d.OriginKind != OriginRegistry || d.VERS == "" {
			t.Errorf("%+v", d)
		}
		if path == "package.json" {
			if d.Name != "widget" || d.VersionConstraint != "^2.1.0" || d.Attributes["catalog_name"] != "default" || d.SourceGroup != "pnpm.overrides" {
				t.Errorf("%+v", d)
			}
		} else if d.Name != "@team/adapter" || d.Attributes["declared_name"] != "adapter" || d.Attributes["selector"] != "parent>adapter" || d.Raw != "adapter@catalog:tools" || d.VersionConstraint != "1.2.3" || d.Attributes["catalog_specifier"] != "npm:@team/adapter@1.2.3" {
			t.Errorf("%+v", d)
		}
	}
}

func TestScanCatalogReplacementOwnership(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, ".yarnrc.yml"), "catalog:\n  widget: 2.0.0\n")
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"resolutions":{"widget":"catalog:"},"pnpm":{"overrides":{"widget":"catalog:"}}}`)
	mustWriteFile(t, filepath.Join(root, "standalone", "pnpm-workspace.yaml"), "overrides:\n  helper: 'catalog:'\n  missing: 'catalog:other'\ncatalog:\n  helper: 1.0.0\n")
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, group, version string }{
		{"package.json", "resolutions", "2.0.0"},
		{"standalone/pnpm-workspace.yaml", "overrides", "1.0.0"},
	} {
		s := sourceForPath(t, result, tc.path)
		if len(s.Dependencies) != 2 || s.Analysis.Extraction != ExtractionPartial || len(s.Diagnostics) != 1 || s.Diagnostics[0].Code != "javascript-catalog-unresolved" {
			t.Fatalf("%+v", s)
		}
		for _, d := range s.Dependencies {
			if d.SourceGroup == tc.group && d.Name != "missing" {
				if d.VersionConstraint != tc.version {
					t.Errorf("%+v", d)
				}
			} else if d.OriginKind != "" || d.VersionConstraint != "" {
				t.Errorf("%+v", d)
			}
		}
	}
}

func TestScanRegistryProtocolInManifestAndResolution(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"dependencies":{"react":"npm:^18.2.0"},"resolutions":{"js-yaml@npm:^4.3.0":"npm:4.3.2"}}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "package.json")
	if d := dependencyByName(t, s.Dependencies, "react"); d.VersionConstraint != "^18.2.0" || d.SourceGroup != "dependencies" {
		t.Fatalf("%+v", d)
	}
	if d := dependencyByName(t, s.Dependencies, "js-yaml"); d.VersionConstraint != "4.3.2" || d.Attributes["selector"] != "js-yaml@npm:^4.3.0" {
		t.Fatalf("%+v", d)
	}
}

func TestScanLegacyCorepackPin(t *testing.T) {
	const raw = "yarn@1.22.22+sha1.0123456789abcdef0123456789abcdef01234567"
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{"packageManager":"`+raw+`"}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "package.json")
	d := dependencyByName(t, s.Dependencies, "yarn")
	if d.VersionConstraint != "1.22.22" || d.Raw != raw || d.SourceGroup != "packageManager" {
		t.Fatalf("%+v", d)
	}
}

func TestScanAdditionalPackageManagers(t *testing.T) {
	root := t.TempDir()
	managers := map[string]string{"nub": "0.8.3", "aube": "1"}
	for name, version := range managers {
		raw := name + "@" + version
		mustWriteFile(t, filepath.Join(root, name, "package.json"), `{"packageManager":"`+raw+`"}`)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for name, version := range managers {
		deps := sourceForPath(t, result, name+"/package.json").Dependencies
		if len(deps) != 1 || deps[0].Name != name || deps[0].VersionConstraint != version || deps[0].Version != "" || deps[0].SourceGroup != "packageManager" {
			t.Errorf("%s: %+v", name, deps)
		}
	}
}

func TestScanYarnWorkspaceResolutionPath(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "package.json"), `{
		"workspaces":["packages/@team/*"],
		"resolutions":{"widget@npm:^2":"workspace:packages/@team/widget"}
	}`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	d := dependencyByName(t, sourceForPath(t, result, "package.json").Dependencies, "widget")
	if d.OriginKind != OriginWorkspace || d.VersionConstraint != "" || d.Attributes["protocol"] != "workspace" || d.Attributes["path"] != "packages/@team/widget" || d.Attributes["selector"] != "widget@npm:^2" {
		t.Errorf("%+v", d)
	}
	if _, ok := javascriptReplacement("pnpm.overrides", "widget", "workspace:packages/widget"); ok {
		t.Error("accepted a Yarn workspace path in pnpm overrides")
	}
}

func TestScanBareYarnWorkspaceResolution(t *testing.T) {
	for _, tc := range []struct {
		name    string
		members []string
		want    bool
	}{
		{"owned", []string{"packages/lib"}, true},
		{"missing", nil, false},
		{"outside", []string{"other/lib"}, false},
		{"ambiguous", []string{"packages/a", "packages/b"}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "package.json"), `{"packageManager":"yarn@4.1.0","workspaces":["packages/*"],"resolutions":{"@team/lib":"workspace:"}}`)
			for _, member := range tc.members {
				mustWriteFile(t, filepath.Join(root, member, "package.json"), `{"name":"@team/lib","version":"1.0.0"}`)
			}
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			s := sourceForPath(t, result, "package.json")
			if !tc.want {
				if len(s.Dependencies) != 1 || s.Dependencies[0].Name != "yarn" || s.Analysis.Extraction != ExtractionPartial || len(s.Diagnostics) != 1 {
					t.Fatalf("%+v", s)
				}
				return
			}
			d := dependencyByName(t, s.Dependencies, "@team/lib")
			if d.OriginKind != OriginWorkspace || d.Version != "" || d.VersionConstraint != "" || d.Raw != "@team/lib@workspace:" || s.Analysis.Extraction != ExtractionComplete {
				t.Fatalf("%+v", s)
			}
		})
	}
}
