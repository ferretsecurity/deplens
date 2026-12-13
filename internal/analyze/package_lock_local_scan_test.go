package analyze

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

const unnamedPackageLockLink = `{"lockfileVersion":3,"packages":{"":{"devDependencies":{"alias":"file:workspace"}},"node_modules/alias":{"link":true,"resolved":"workspace"},"workspace":{"version":"1.2.3"}}}`

func TestScanPackageLockLocalManifestNames(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	const canonical = `{"name":"@local/canonical","version":"1.2.3"}`
	tests := []struct {
		name, target, manifestPath, manifest string
		lockfile, installPath, version       string
		lockVersion                          int
		ignore                               []string
		prepare                              func(*testing.T, string)
		noLink, missingRecord, noVersion     bool
		lockName, installName, want          string
	}{
		{name: "v3 nested scoped alias", installPath: "node_modules/parent/node_modules/@scope/alias", target: "workspace", manifestPath: "workspace/package.json", manifest: canonical, want: "@local/canonical"},
		{name: "v2 shrinkwrap sibling", lockVersion: 2, lockfile: "nested/npm-shrinkwrap.json", target: "../workspace", manifestPath: "workspace/package.json", manifest: canonical, want: "@local/canonical"},
		{name: "v3 parent manifest", lockfile: "nested/package-lock.json", target: "..", manifestPath: "package.json", manifest: canonical, want: "@local/canonical"},
		{name: "legacy v prefix exact match", version: "v1.2.3", manifest: `{"name":"@local/canonical","version":"v1.2.3"}`, want: "@local/canonical"},
		{name: "version mismatch", manifest: `{"name":"@local/canonical","version":"1.2.4"}`},
		{name: "different literal version", version: "v1.2.3", manifest: canonical},
		{name: "range", version: "^1.2.3", manifest: `{"name":"@local/canonical","version":"^1.2.3"}`},
		{name: "abbreviated version", version: "1.2", manifest: `{"name":"@local/canonical","version":"1.2"}`},
		{name: "missing version", noVersion: true, manifest: canonical},
		{name: "missing manifest"},
		{name: "malformed json", manifest: `{"name":"@local/canonical","version":"1.2.3"`},
		{name: "missing name", manifest: `{"version":"1.2.3"}`},
		{name: "case-sensitive fields", manifest: `{"Name":"@local/canonical","Version":"1.2.3"}`},
		{name: "exact keys win over mixed case", manifest: `{"name":"@local/canonical","version":"1.2.3","Name":"unrelated","Version":"1.2.4"}`, want: "@local/canonical"},
		{name: "mixed-case version", manifest: `{"name":"@local/canonical","Version":"1.2.3"}`},
		{name: "invalid field type", manifest: `{"name":["@local/canonical"],"version":"1.2.3"}`},
		{name: "invalid name", manifest: `{"name":"../canonical","version":"1.2.3"}`},
		{name: "directory as manifest", prepare: func(t *testing.T, root string) {
			if err := os.MkdirAll(filepath.Join(root, "workspace", "package.json"), 0o755); err != nil {
				t.Fatal(err)
			}
		}},
		{name: "ignored vendor", target: "vendor/workspace", manifest: canonical, ignore: []string{"vendor"}},
		{name: "ignored custom path", target: "nested/custom/workspace", manifest: canonical, ignore: []string{"custom"}},
		{name: "target escapes root", target: "../../workspace", prepare: func(t *testing.T, root string) {
			mustWriteFile(t, filepath.Join(filepath.Dir(root), "workspace", "package.json"), canonical)
		}},
		{name: "malformed dot segments", target: "vendor/../workspace", manifestPath: "workspace/package.json", manifest: canonical, ignore: []string{"vendor"}},
		{name: "malformed windows separators", target: `nested\workspace`, manifestPath: "nested/workspace/package.json", manifest: canonical},
		{name: "malformed URL", target: "file:workspace", manifestPath: "workspace/package.json", manifest: canonical},
		{name: "malformed install entry", installPath: "node_modules/alias/extra", manifest: canonical},
		{name: "explicit target name", lockName: "locked", manifest: canonical, want: "locked"},
		{name: "explicit install name", installName: "locked", manifest: canonical},
		{name: "missing target record", missingRecord: true, manifest: canonical},
		{name: "no installed link", noLink: true, manifest: canonical},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			root := filepath.Join(t.TempDir(), "scan")
			if tc.lockfile == "" {
				tc.lockfile = "package-lock.json"
			}
			if tc.lockVersion == 0 {
				tc.lockVersion = 3
			}
			if tc.target == "" {
				tc.target = "workspace"
			}
			if tc.manifestPath == "" {
				tc.manifestPath = tc.target + "/package.json"
			}
			if tc.version == "" && !tc.noVersion {
				tc.version = "1.2.3"
			}
			if tc.installPath == "" {
				tc.installPath = "node_modules/alias"
			}
			installedName := packageNameFromNodeModulesPath(tc.installPath)
			packages := map[string]packageLockPackage{
				"":             {DevDependencies: map[string]json.RawMessage{installedName: json.RawMessage(`"file:workspace"`)}},
				tc.installPath: {Name: tc.installName, Version: tc.version, Link: !tc.noLink, Resolved: tc.target},
			}
			if !tc.missingRecord {
				packages[tc.target] = packageLockPackage{Name: tc.lockName, Version: tc.version}
			}
			lock, err := json.Marshal(packageLockFile{LockfileVersion: json.RawMessage(strconv.Itoa(tc.lockVersion)), Packages: packages})
			if err != nil {
				t.Fatal(err)
			}
			mustWriteFile(t, filepath.Join(root, tc.lockfile), string(lock))
			if tc.manifest != "" {
				mustWriteFile(t, filepath.Join(root, tc.manifestPath), tc.manifest)
			}
			if tc.prepare != nil {
				tc.prepare(t, root)
			}
			wantName := tc.want
			if wantName == "" {
				wantName = installedName
			}
			assertPackageLockLocalName(t, root, tc.lockfile, tc.ignore, ruleset, installedName, wantName, tc.version)
		})
	}
}

func TestScanPackageLockLocalManifestSymlinks(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	const manifest = `{"name":"canonical","version":"1.2.3"}`
	for _, tc := range []struct{ link, target string }{
		{"workspace/package.json", "vendor/hidden/package.json"},
		{"workspace", "vendor/hidden"},
		{"package-lock.json", "lock.json"},
	} {
		t.Run(tc.link, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "vendor/hidden/package.json"), manifest)
			if tc.link == "package-lock.json" {
				mustWriteFile(t, filepath.Join(root, "lock.json"), unnamedPackageLockLink)
				mustWriteFile(t, filepath.Join(root, "workspace/package.json"), manifest)
			} else {
				mustWriteFile(t, filepath.Join(root, "package-lock.json"), unnamedPackageLockLink)
			}
			link := filepath.Join(root, tc.link)
			if err := os.MkdirAll(filepath.Dir(link), 0o755); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(filepath.Join(root, tc.target), link); err != nil {
				t.Skipf("symlinks unavailable: %v", err)
			}
			assertPackageLockLocalName(t, root, "package-lock.json", []string{"vendor"}, ruleset, "alias", "alias", "1.2.3")
		})
	}
}

func TestScanPackageLockLocalManifestRequiresJavaScriptAnalyzer(t *testing.T) {
	const rules = `
rules:
  - id: js-npm-lock
    package-type: npm
    form: lockfile
    roles: [resolution]
    filename-regex: '^package-lock\.json$'
    analyzer:
      type: package-lock
  - id: DETECTOR
    form: other
    roles: [inventory]
    filename-regex: '^package\.json$'
    analyzer:
      type: json
      exists-any: [name]
`
	for _, detector := range []string{"custom-inventory", "js"} {
		t.Run(detector, func(t *testing.T) {
			root := t.TempDir()
			rulesPath := filepath.Join(root, "rules.yaml")
			mustWriteFile(t, rulesPath, strings.Replace(rules, "DETECTOR", detector, 1))
			ruleset, err := LoadRulesFile(rulesPath)
			if err != nil {
				t.Fatal(err)
			}
			mustWriteFile(t, filepath.Join(root, "package-lock.json"), unnamedPackageLockLink)
			mustWriteFile(t, filepath.Join(root, "workspace/package.json"), `{"name":"canonical","version":"1.2.3"}`)
			assertPackageLockLocalName(t, root, "package-lock.json", nil, ruleset, "alias", "alias", "1.2.3")
		})
	}
}

func TestScanPackageLockLocalManifestRequiresCanonicalWalkPath(t *testing.T) {
	if filepath.Separator == '\\' {
		t.Skip("backslashes are path separators")
	}
	root := t.TempDir()
	lock := strings.ReplaceAll(unnamedPackageLockLink, "workspace", "nested/workspace")
	mustWriteFile(t, filepath.Join(root, "package-lock.json"), lock)
	mustWriteFile(t, filepath.Join(root, `nested\workspace/package.json`), `{"name":"canonical","version":"1.2.3"}`)
	assertPackageLockLocalName(t, root, "package-lock.json", nil, mustLoadDefaultRules(t), "alias", "alias", "1.2.3")
}

func assertPackageLockLocalName(t *testing.T, root, lockfile string, ignore []string, ruleset Ruleset, alias, name, version string) {
	t.Helper()
	result, err := Scan(root, ignore, ruleset)
	if err != nil {
		t.Fatal(err)
	}
	for _, source := range result.Sources {
		if source.Path != lockfile {
			continue
		}
		if len(source.Dependencies) != 1 || len(source.Diagnostics) != 0 {
			t.Fatalf("expected one lock dependency with no diagnostics, got %+v", source)
		}
		dep := source.Dependencies[0]
		raw := alias
		if version != "" {
			raw += "@" + version
		}
		declared := ""
		if name != alias {
			declared = alias
		}
		if dep.Name != name || dep.Version != version || dep.Raw != raw || dep.SourceGroup != "devDependencies" ||
			dep.Attributes["declared_name"] != declared || dep.OriginKind != "" {
			t.Fatalf("expected name=%q version=%q raw=%q declared_name=%q with devDependencies, got %+v", name, version, raw, declared, dep)
		}
		return
	}
	t.Fatalf("expected lock source at %q", lockfile)
}
