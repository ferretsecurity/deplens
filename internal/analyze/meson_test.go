package analyze

import (
	"path/filepath"
	"reflect"
	"testing"
)

func TestMesonFixturesExtractDependencyReferences(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	testCases := []struct {
		name       string
		fixtureDir string
		want       []DependencyReference
	}{
		{
			name:       "compiler library",
			fixtureDir: "meson-find-library",
			want: []DependencyReference{
				{PackageType: "generic", Raw: "m", Name: "m", SourceGroup: "find_library", Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:       "python installation and compiler library",
			fixtureDir: "meson-python-installation",
			want: []DependencyReference{
				{PackageType: "generic", Raw: "python", Name: "python", SourceGroup: "dependency", Relationship: RelationshipDirect, Scope: ScopeRuntime},
				{PackageType: "generic", Raw: "m", Name: "m", SourceGroup: "find_library", Relationship: RelationshipDirect, Scope: ScopeRuntime},
			},
		},
		{
			name:       "dependency-free Python package",
			fixtureDir: "meson-empty",
			want:       []DependencyReference{},
		},
	}

	for _, tc := range testCases {
		t.Run(tc.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "cpp", tc.fixtureDir), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v, want one", result.Sources)
			}
			source := result.Sources[0]
			if source.Detector != "cpp-meson" {
				t.Fatalf("detector = %q, want cpp-meson", source.Detector)
			}
			wantAnalysis := SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete}
			if len(tc.want) > 0 {
				wantAnalysis.Presence = PresencePresent
			}
			if source.Analysis != wantAnalysis {
				t.Fatalf("analysis = %+v, want %+v", source.Analysis, wantAnalysis)
			}
			if !reflect.DeepEqual(source.Dependencies, tc.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, tc.want)
			}
		})
	}
}

func TestMesonLiteralVersions(t *testing.T) {
	for _, tc := range []struct{ body, want string }{
		{`dependency('zlib', version: ['>=1.2.0', '<2.0.0'])`, `['>=1.2.0', '<2.0.0']`},
		{`dependency('zlib', version: [ '>=1.2.0', # lower bound
 '<2.0.0', ])`, `['>=1.2.0', '<2.0.0']`},
		{`dependency('zlib', version: '>=1.2.0')`, `>=1.2.0`},
		{`dependency('zlib', version: version_var)`, ``},
		{`dependency('zlib', other_version: '>=9')`, ``},
		{`dependency('zlib', version: '>=1.' + minor)`, ``},
		{`dependency('zlib', version: ['>=1.2.0'] + extra)`, ``},
		{`dependency('zlib', version: ['>=1.2.0', upper_bound])`, ``},
		{`dependency('zlib', fallback: ['sub', 'version: >=9'])`, ``},
	} {
		t.Run(tc.body, func(t *testing.T) {
			got, err := (mesonParser{}).Analyze("meson.build", []byte(tc.body))
			if err != nil || len(got.Dependencies) != 1 {
				t.Fatalf("Analyze = %+v, %v", got, err)
			}
			dep := got.Dependencies[0]
			wantRaw := "zlib"
			if tc.want != "" {
				wantRaw += "@" + tc.want
			}
			if dep.VersionConstraint != tc.want || dep.Raw != wantRaw {
				t.Fatalf("dependency = %+v, want constraint %q and raw %q", dep, tc.want, wantRaw)
			}
		})
	}
}

func TestMesonIgnoresCallsInStrings(t *testing.T) {
	const source = `project('example', 'c')
message('''Example: dependency('fake') # not a comment
cc.find_library('fake-lib')
py = import('python').find_installation()
py.dependency()
''')
message("dependency('also-fake')")
# dependency('commented')
real = dependency('zlib', version: '''>=1.2.0''')
cc.find_library('m')
`
	got, err := (mesonParser{}).Analyze("meson.build", []byte(source))
	if err != nil || len(got.Dependencies) != 2 {
		t.Fatalf("Analyze = %+v, %v", got, err)
	}
	if got.Dependencies[0].Name != "zlib" || got.Dependencies[0].VersionConstraint != ">=1.2.0" || got.Dependencies[1].Name != "m" {
		t.Fatalf("dependencies = %+v", got.Dependencies)
	}
}

func TestMesonNameVariables(t *testing.T) {
	for _, tc := range []struct{ prefix, want string }{
		{"pkg = 'zlib'", "zlib"},
		{"pkg = 'a'\npkg = 'zlib'", "zlib"},
		{"pkg = 'a'\npkg = get_option('lib')", ""},
		{"pkg = 'a'\nif enabled\n pkg = 'b'\nendif", ""},
		{"message('''\npkg = 'fake'\n''')", ""},
		{"# pkg = 'fake'", ""},
		{"pkg = 'a'\nset_variable('pkg', 'b')", ""},
		{"pkg = 'a'\nforeach pkg : names", ""},
	} {
		got, err := (mesonParser{}).Analyze("meson.build", []byte(tc.prefix+"\ndependency(pkg, version: '>=1.2.0')"))
		if err != nil {
			t.Fatal(err)
		}
		if tc.want == "" {
			if len(got.Dependencies) != 0 || got.Analysis.Extraction != ExtractionUnsupported || len(got.Diagnostics) == 0 {
				t.Errorf("%s: %+v", tc.prefix, got)
			}
		} else if len(got.Dependencies) != 1 || got.Dependencies[0].Name != tc.want || got.Dependencies[0].VersionConstraint != ">=1.2.0" {
			t.Errorf("%s: %+v", tc.prefix, got)
		}
	}
}
