package analyze

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestSetupPyRequirementTable(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	b, err := os.ReadFile("../../testdata/python/setup-table/setup.py")
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, old, new string
		want           []string
	}{
		{"used keys only", "", "", []string{"httpx>=0.26", "pytest>=8"}},
		{"decorated lookup", "def deps_list", "@custom\ndef deps_list", nil},
		{"other mapping", "b: a", "a: b", nil},
		{"other key", "deps[pkg]", "deps['unused']", nil},
		{"rebound mapping", "runtime =", "deps.clear()\nruntime =", nil},
		{"alias", "runtime =", "alias = deps\nalias.clear()\nruntime =", nil},
		{"modified list", "groups =", "runtime.clear()\ngroups =", []string{"pytest>=8"}},
		{"call mutation", "setup(install", "setup(name=runtime.clear(), install", []string{"pytest>=8"}},
		{"changed group", "    version =", "    groups.clear()\n    version =", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), strings.Replace(string(b), tc.old, tc.new, 1))
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			s := sourceForPath(t, result, "setup.py")
			if !slices.Equal(dependencyNames(s.Dependencies), tc.want) || s.Analysis.Extraction == ExtractionComplete {
				t.Fatalf("%+v", s)
			}
		})
	}
}

func TestSetupPyPartialExtraGroups(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		body string
		want []string
	}{
		{"groups['all'] = list(set(sum(groups.values(), [])))", []string{"pytest>=8"}},
		{"groups['all'] = list(set(sum([*groups.values()], [])))", []string{"pytest>=8"}},
		{"if flag:\n    groups['other'] = dynamic()\ngroups['doc'] = ['sphinx']", []string{"pytest>=8", "sphinx"}},
		{"if flag:\n    groups['test'] = []", nil},
		{"globals()['groups'] = {}", nil},
		{"groups['all'] = list(set(sum(groups.values(), [])))\ngroups['test'].clear()", nil},
		{"for key in ['test']:\n    groups[key].clear()", nil},
		{"groups['all'] = (lambda: groups['test'])()", nil},
		{"groups['all'] = unknown(groups.values())", nil},
		{"groups['all'] = [groups.pop('test')]", nil},
		{"groups['all'] = groups['missing'] + ['bad']", nil},
		{"groups[key] = []", nil},
	} {
		t.Run(tc.body, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), "from setuptools import setup\ngroups = {'test':['pytest>=8']}\n"+tc.body+"\nsetup(extras_require=groups)\n")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			s := sourceForPath(t, result, "setup.py")
			if !slices.Equal(dependencyNames(s.Dependencies), tc.want) || s.Analysis.Extraction == ExtractionComplete {
				t.Fatalf("%+v", s)
			}
		})
	}
}
