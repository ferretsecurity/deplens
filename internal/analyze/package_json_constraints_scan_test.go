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
	if len(s.Dependencies) != 6 || s.Analysis.Extraction != ExtractionComplete || !s.constraintsOnly {
		t.Fatalf("%+v", s)
	}
	for _, dep := range s.Dependencies {
		if dep.Relationship != RelationshipInconclusive {
			t.Fatalf("%+v", dep)
		}
		switch dep.Name {
		case "node", "pnpm", "atom", "parcel":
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
	if len(s.Dependencies) != 3 || !s.constraintsOnly || s.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", s)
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
