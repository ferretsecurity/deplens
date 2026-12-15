package analyze

import "testing"

func TestReplacementPackageName(t *testing.T) {
	for _, tc := range []struct{ group, selector, want string }{
		{"resolutions", "**/@team/lib", "@team/lib"},
		{"resolutions", "@scope/parent/child@npm:^2", "child"},
		{"resolutions", "**/*", ""},
		{"pnpm.overrides", "foo@>=1.0.0 <2.0.0", "foo"},
		{"pnpm.overrides", "foo@>1", "foo"},
		{"pnpm.overrides", "foo@2>@scope/bar@<4", "@scope/bar"},
		{"pnpm.overrides", "foo@", ""},
		{"resolutions", "foo@", ""},
		{"overrides", "foo@", "foo"},
		{"overrides", "@scope/foo@", "@scope/foo"},
		{"overrides", "foo@@", ""},
		{"overrides", "foo@npm:", ""},
		{"overrides", "@scope/@", ""},
	} {
		if got := replacementPackageName(tc.group, tc.selector); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.selector, got, tc.want)
		}
	}
}

func TestPackageJSONConstraintDiagnostics(t *testing.T) {
	got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{"engines":{"node":true,"custom":"2"},"resolutions":{"lib":"npm:other@1.2.3","bad":false},"pnpm":{"overrides":{"removed":"-"}}}`))
	if err != nil || len(got.Diagnostics) != 2 || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	dep := got.Dependencies[0]
	if dep.Name != "other" || dep.Attributes["declared_name"] != "lib" || dep.SourceGroup != "resolutions" {
		t.Fatalf("%+v", dep)
	}
}

func TestManagerPinsPreserveRawIntegrity(t *testing.T) {
	raw := "pnpm@10.15.0+sha256.0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	got, ok := packageManagerRequirement(raw)
	if !ok || got.Raw != raw || got.VersionConstraint != "10.15.0" || got.Name != "pnpm" {
		t.Fatalf("%+v", got)
	}
	if pin, ok := packageManagerRequirement("vlt@1.9.0"); !ok || pin.Name != "vlt" || pin.VersionConstraint != "1.9.0" {
		t.Fatalf("unexpected vlt pin %+v", pin)
	}
	for _, value := range []string{"npm@latest", "yarn@https://example.org/yarn.js", "unknown@1.2.3", "npm@01", "npm@11.", "pnpm@8.15.9+", "vlt@^1.9.0"} {
		if _, ok := packageManagerRequirement(value); ok {
			t.Errorf("unexpected pin %q", value)
		}
	}
}

func TestDevelopmentToolRequirements(t *testing.T) {
	got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{
  "volta":{"extends":"../package.json","yarn":"4.6.0","node":false},
  "devEngines":{
    "runtime":[{"name":"node","version":"20.x || 24.x"},{"name":"deno"},{"name":"custom","version":"1"}],
    "packageManager":{"name":"pnpm","version":"^10.0.0","onFail":"warn"},
    "os":{"name":"linux"}
  }
 }`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 4 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, d := range got.Dependencies {
		if d.PackageType != "generic" || d.Scope != ScopeBuild || d.OriginKind != "" || d.Relationship != RelationshipInconclusive {
			t.Errorf("%+v", d)
		}
	}
	for _, test := range []struct{ name, group, version string }{
		{"node", "devEngines.runtime", "20.x || 24.x"}, {"deno", "devEngines.runtime", ""},
		{"pnpm", "devEngines.packageManager", "^10.0.0"}, {"yarn", "volta", "4.6.0"},
	} {
		d := dependencyByName(t, got.Dependencies, test.name)
		if d.VersionConstraint != test.version || d.SourceGroup != test.group {
			t.Errorf("%+v", d)
		}
	}
}

func TestPackageJSONHostEngines(t *testing.T) {
	got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{"engines":{
  "HBuilderX":"^3.99","uni-app-x":"^4.03","mailspring":"*",
  "git":">=2.11.0","bbPluginSdk":">=0.4.8","bbpluginsdk":"1.0",
  "hydrooj":">=5.0.0-alpha.1","sigmaFileManager":">=2.0.0","install-node":"6.9.2",
  "kitten":1,"parcel":"2.x","custom":"1.0.0","atom":"file:../atom"
 }}`))
	if err != nil || len(got.Diagnostics) != 2 || len(got.Dependencies) != 9 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, dep := range got.Dependencies {
		switch dep.Name {
		case "HBuilderX", "parcel", "git", "install-node":
			if dep.Scope != ScopeBuild {
				t.Errorf("%+v", dep)
			}
		case "uni-app-x", "mailspring", "bbPluginSdk", "hydrooj", "sigmaFileManager":
			if dep.Scope != ScopeRuntime {
				t.Errorf("%+v", dep)
			}
		default:
			t.Errorf("unexpected engine %+v", dep)
		}
		if dep.Raw != dep.Name+"@"+dep.VersionConstraint || dep.PackageType != "generic" {
			t.Errorf("%+v", dep)
		}
	}
}

func TestEngineManagerRedirects(t *testing.T) {
	got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{"engines":{
  "npm":"please-use-yarn","yarn":"please-use-pnpm","node":"22.x"
 }}`))
	if err != nil || len(got.Diagnostics) != 0 || len(got.Dependencies) != 1 || got.Dependencies[0].Name != "node" {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestYarnPatchReplacement(t *testing.T) {
	const spec = "patch:@team/core@npm%3A1.2.3-beta.1+build#~/.yarn/patches/core.patch"
	dep, ok := yarnPatchReplacement("@team/core", spec)
	if !ok || dep.Raw != "@team/core@"+spec || dep.VersionConstraint != "1.2.3-beta.1+build" || dep.OriginKind != OriginRegistry || dep.Attributes["patch"] != "~/.yarn/patches/core.patch" {
		t.Fatalf("%+v", dep)
	}
	for spec, want := range map[string]string{
		"patch:lib@npm:^2#p":                            "^2",
		"patch:lib@npm%3Alatest#p":                      "latest",
		"patch:lib@patch%3Alib@npm%253A1.2.3%23inner#p": "1.2.3",
	} {
		got, ok := yarnPatchReplacement("lib", spec)
		if !ok || got.VersionConstraint != want || got.Attributes["patch"] != "p" || got.Raw != "lib@"+spec {
			t.Errorf("%s: %+v", spec, got)
		}
	}
	for _, spec := range []string{"patch:other@npm:1.0.0#p", "patch:lib@npm%ZZ1.0.0#p", "patch:lib@file:#p", "patch:lib@npm:1.0.0", "patch:lib@1.2.3#", "patch:lib@https%3A//example.org/lib#p", "patch:lib@npm:^#p", "patch:lib@npm:#p", "patch:lib@patch%3Aother@npm%253A1.2.3%23inner#outer"} {
		if _, ok := yarnPatchReplacement("lib", spec); ok {
			t.Errorf("accepted %q", spec)
		}
	}
}

func TestLocalReplacementBoundaries(t *testing.T) {
	for _, spec := range []string{"link:", "link:https://example.org", "portal: ", "workspace:", "workspace:>", "workspace:other@*", "workspace:@team/other", "workspace:libs/pkg@*", "workspace:libs/../pkg", "workspace:libs//pkg", "workspace:/libs/pkg", "workspace:../bad\npath"} {
		if _, ok := javascriptReplacement("resolutions", "lib", spec); ok {
			t.Errorf("accepted %q", spec)
		}
	}
	for _, group := range []string{"pnpm.overrides", "overrides"} {
		if _, ok := javascriptReplacement(group, "lib", "portal:./pkg"); ok {
			t.Errorf("accepted portal in %s", group)
		}
	}
	for _, spec := range []string{"link:./lib", "workspace:*", "portal:../lib"} {
		if _, ok := npmOverrideReplacement("lib", spec); ok {
			t.Errorf("npm override accepted %q", spec)
		}
	}
}

func TestCatalogReplacementPreservesDeclaration(t *testing.T) {
	deps, messages := javascriptReplacements("resolutions", map[string]any{"parent/widget": "catalog:tools"})
	if len(deps) != 1 || len(messages) != 0 {
		t.Fatalf("%+v %v", deps, messages)
	}
	d := deps[0]
	if d.Name != "widget" || d.Raw != "widget@catalog:tools" || d.VersionConstraint != "" || d.OriginKind != "" || d.Attributes["selector"] != "parent/widget" || d.Relationship != RelationshipInconclusive {
		t.Fatalf("%+v", d)
	}
}

func TestManagerPinPreservesNonIntegrityMetadata(t *testing.T) {
	for _, version := range []string{
		"1.2.3+sha1.abc",
		"1.2.3+sha1.0123456789abcdef0123456789abcdef0123456g",
		"1.2.3+build.0123456789abcdef0123456789abcdef01234567",
	} {
		pin, ok := packageManagerRequirement("yarn@" + version)
		if !ok || pin.VersionConstraint != version {
			t.Errorf("%s: %+v", version, pin)
		}
	}
}

func TestManagerPartialRequirements(t *testing.T) {
	for _, raw := range []string{"npm@11", "yarn@3", "bun@0", "pnpm@9.12"} {
		dep, ok := packageManagerRequirement(raw)
		if !ok || dep.Raw != raw || dep.Name+"@"+dep.VersionConstraint != raw || dep.Version != "" || dep.Scope != ScopeBuild {
			t.Errorf("%s: %+v", raw, dep)
		}
	}
}

func TestDevelopmentManagerIntegrity(t *testing.T) {
	const hashed = "4.19.0+sha256.070ffef2a2b6877cd871864c16e29e8dd64a1a69070ffef2a2b6877cd871864c"
	for _, tc := range []struct{ field, name, version, want string }{
		{"packageManager", "yarn", hashed, "4.19.0"},
		{"packageManager", "pnpm", "9.0.0+custom.123", "9.0.0+custom.123"},
		{"runtime", "node", hashed, hashed},
	} {
		data := `{"devEngines":{"` + tc.field + `":{"name":"` + tc.name + `","version":"` + tc.version + `"}}}`
		got, err := (packageJSONParser{}).Analyze("package.json", []byte(data))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatalf("%+v %v", got, err)
		}
		d := got.Dependencies[0]
		if d.Raw != tc.name+"@"+tc.version || d.VersionConstraint != tc.want || d.Relationship != RelationshipInconclusive {
			t.Errorf("%+v", d)
		}
	}
}

func TestFirefoxEngineVersions(t *testing.T) {
	for _, spec := range []string{">=38.0a1", "<120.0b12", "115.0.2"} {
		data := `{"engines":{"firefox":"` + spec + `"}}`
		got, err := (packageJSONParser{}).Analyze("package.json", []byte(data))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatalf("%+v %v", got, err)
		}
		d := got.Dependencies[0]
		if d.Name != "firefox" || d.Scope != ScopeRuntime || d.VersionConstraint != spec || d.Raw != "firefox@"+spec || d.Version != "" {
			t.Errorf("%+v", d)
		}
	}
	for _, spec := range []string{"unknown", "38.0a", ">=38.0a1 junk", "https://example.org", "38.0b1/2"} {
		data := `{"engines":{"firefox":"` + spec + `"}}`
		got, err := (packageJSONParser{}).Analyze("package.json", []byte(data))
		if err != nil || len(got.Dependencies) != 0 || len(got.Diagnostics) == 0 {
			t.Errorf("%s: %+v %v", spec, got, err)
		}
	}
}

func TestEsyManifestResolution(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	const spec = "team/pkg:custom.json#" + commit
	d, ok := javascriptReplacement("resolutions", "@team/pkg", spec)
	if !ok || d.Name != "@team/pkg" || d.Raw != "@team/pkg@"+spec || d.OriginKind != OriginGit || d.VersionConstraint != "" ||
		d.Attributes["source_url"] != "team/pkg" || d.Attributes["manifest"] != "custom.json" || d.Attributes["source_ref"] != commit {
		t.Fatalf("%+v", d)
	}
	for _, invalid := range []string{"team/pkg:custom.json#main", "team/pkg:../custom.json#" + commit, "team/pkg:script.sh#" + commit} {
		if _, ok := javascriptReplacement("resolutions", "pkg", invalid); ok {
			t.Errorf("accepted %q", invalid)
		}
	}
	if _, ok := javascriptReplacement("pnpm.overrides", "pkg", spec); ok {
		t.Error("accepted an esy manifest in pnpm overrides")
	}
}

func TestManagerWithTruncatedBuildMetadata(t *testing.T) {
	got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{"packageManager":"pnpm@8.15.9+"}`))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "pnpm" || d.Raw != "pnpm@8.15.9+" || d.Version != "" || d.VersionConstraint != "" || d.SourceGroup != "packageManager" {
		t.Errorf("%+v", d)
	}
	for _, spec := range []string{"unknown@1.2.3+", "npm@+", "npm@1+", "npm@1.2.3++", "npm@1.2.3+meta+", "npm@latest+"} {
		got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{"packageManager":"`+spec+`"}`))
		if err != nil || len(got.Dependencies) != 0 {
			t.Errorf("%s: %+v %v", spec, got, err)
		}
	}
}

func TestPNPMArchiveTemplate(t *testing.T) {
	const spec = "@BUILD_DIR@/packages/lib-@VERSION@.tgz"
	deps, messages := javascriptReplacements("pnpm.overrides", map[string]any{"@team/lib": spec})
	if len(deps) != 1 || len(messages) != 0 {
		t.Fatalf("%+v %v", deps, messages)
	}
	d := deps[0]
	if d.Name != "@team/lib" || d.Raw != "@team/lib@"+spec || d.OriginKind != OriginPath || d.Attributes["path"] != spec || d.VersionConstraint != "" || d.Relationship != RelationshipInconclusive {
		t.Errorf("%+v", d)
	}
	for _, invalid := range []string{"@ROOT@/../lib.tgz", "@ROOT@//lib.tgz", "@ROOT@/lib.js", "@scope/lib.tgz", "@ROOT@/https://example.org/lib.tgz"} {
		if _, ok := javascriptReplacement("pnpm.overrides", "lib", invalid); ok {
			t.Errorf("accepted %q", invalid)
		}
	}
}

func TestYarnPatchAlias(t *testing.T) {
	const spec = "patch:@team/lib@1.2.3#./lib.patch"
	d, ok := yarnPatchReplacement("local", spec)
	if !ok || d.Name != "@team/lib" || d.Raw != "local@"+spec || d.VersionConstraint != "1.2.3" ||
		d.Attributes["declared_name"] != "local" || d.Attributes["patch"] != "./lib.patch" || d.OriginKind != OriginRegistry {
		t.Fatalf("%+v", d)
	}
	for _, spec := range []string{"patch:lib@^1.2.3#p", "patch:lib@1#p", "patch:../lib@1.2.3#p", "patch:local@patch%3Alib@1.2.3%23inner#outer"} {
		if _, ok := yarnPatchReplacement("local", spec); ok {
			t.Errorf("accepted %q", spec)
		}
	}
}
