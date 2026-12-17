package analyze

import (
	"slices"
	"strings"
	"testing"
)

func TestFilteredRequirementGroups(t *testing.T) {
	const source = `from setuptools import setup
groups = {"main": ["core"], "private": ["hidden"], "dev": ["lint"], "full": ["docs"]}
groups["full"].extend(groups["dev"])
install_requires = groups["main"]
extras = {key: value for key, value in groups.items() if key not in ["main", "private"]}
setup(install_requires=install_requires, extras_require=extras)
`
	for _, tc := range []struct{ name, old, new string }{
		{"selected", "", ""},
		{"positive filter", "not in", "in"},
		{"discarded values", "key: value", "key: []"},
		{"alias", "extras =", "alias = groups\nextras ="},
		{"cleared", "extras =", "groups['dev'].clear()\nextras ="},
		{"excluded extension", `extend(groups["dev"])`, `extend(groups["private"])`},
		{"late mutation", "setup(install", "extras.clear()\nsetup(install"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			text := strings.Replace(source, tc.old, tc.new, 1)
			got := pythonSetupFragments([]byte(text), strings.LastIndex(text, "(install"))
			if tc.old == "" {
				if !slices.Equal(got["install_requires"], []string{"core"}) || !slices.Equal(got["extras_require"], []string{"lint", "docs"}) {
					t.Fatal(got)
				}
			} else if len(got["extras_require"]) != 0 {
				t.Fatal(got)
			}
		})
	}
}

func TestScanVersionMapFallback(t *testing.T) {
	const src = `import os
import importlib.util
from setuptools import setup
base = os.path.abspath(os.path.dirname(__file__))
path = os.path.join(base, "..", "lib", "versions.py")
if not os.path.exists(path):
    path = os.path.join(base, "versions.py")
spec = importlib.util.spec_from_file_location("versions", path)
resolver = importlib.util.module_from_spec(spec)
spec.loader.exec_module(resolver)
deps = ["unchanged>=1", "replaced"]
optional = {"test": ["tools"], "old": ["discarded"]}
optional["old"] = other
deps = resolver.resolve(deps)
optional = {k: resolver.resolve(v) for k,v in optional.items()}
if __name__ == "__main__":
    setup(install_requires=deps, extras_require=optional)
`
	const helper = `pins = {"replaced": "alt"}
def resolve(requirements):
    result = [pins.get(name, name) for name in requirements]
    return [dep for group in result for dep in (group if isinstance(group, list) else [group])]
`
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, setup, helper string
		want                []string
	}{
		{"literal fallback", src, helper, []string{"tools", "unchanged>=1"}},
		{"no helper", src, "", nil},
		{"different fallback", src, strings.Replace(helper, "name, name", "name, 'other'", 1), nil},
		{"filtered", src, strings.Replace(helper, "in requirements]", "in requirements if False]", 1), nil},
		{"rebound", strings.Replace(src, "deps = [", "resolver = other\ndeps = [", 1), helper, nil},
		{"different function", strings.ReplaceAll(src, ".resolve(", ".transform("), helper, nil},
		{"replaced helper", src, helper + "resolve = other\n", nil},
		{"outside root", strings.Replace(src, `"..", "lib"`, `"..", "..", "lib"`, 1), helper, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, root+"/app/setup.py", tc.setup)
			if tc.helper != "" {
				mustWriteFile(t, root+"/lib/versions.py", tc.helper)
			}
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range result.Sources {
				got = append(got, dependencyNames(s.Dependencies)...)
				if len(s.Dependencies) > 0 && s.Analysis.Extraction != ExtractionPartial {
					t.Fatalf("expected partial analysis: %+v", s)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, tc.want) {
				t.Fatalf("got %v want %v", got, tc.want)
			}
		})
	}
}
