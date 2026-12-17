package analyze

import (
	"slices"
	"strings"
	"testing"
)

func TestSetupDictionarySelections(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const table = "groups={'base':['core==2'], 'web':['http'], 'unused':['skip']}\n"
	const opts = "opts=dict(name='demo',scripts=[])\n"
	const add = "deps=load()\ndeps+=['core==2']\n"
	const assign = "opts['install_requires']=deps\n"
	const call = "setup(**opts)"
	for _, tc := range []struct {
		name, code string
		want       []string
	}{
		{"selected", table + "deps=groups['base']\nweb=groups['base']+groups['web']\nsetup(install_requires=deps,extras_require={'web':web})", []string{"core==2", "http"}},
		{"release", opts + add + "if 'preview' in version:\n    deps=[d for d in deps if allowed(d)]\n" + assign + "opts.pop('scripts',None)\n" + call, []string{"core==2"}},
		{"literal list", opts + "deps=['first']\ndeps+=['second']\n" + assign + call, []string{"first", "second"}},
		{"unknown key", table + "setup(install_requires=groups[key])", nil},
		{"unused alias", table + "alias=groups\nsetup(install_requires=groups['base'])", nil},
		{"mutated", table + "groups['base'].clear()\nsetup(install_requires=groups['base'])", nil},
		{"redefined", table + "groups={'base':['bad']}\nsetup(install_requires=groups['base'])", nil},
		{"duplicate", "groups={'base':['bad'],'base':[]}\nsetup(install_requires=groups['base'])", nil},
		{"overwritten", opts + add + assign + "opts['install_requires']=[]\n" + call, nil},
		{"popped", opts + add + assign + "opts.pop('install_requires',None)\n" + call, nil},
		{"cleared", opts + add + assign + "deps.clear()\n" + call, nil},
		{"alias", opts + add + "alias=opts\n" + assign + call, nil},
		{"conditional mutation", opts + add + "if 'release' in version:\n    deps.clear()\n" + assign + call, nil},
		{"namespace", opts + add + assign + "exec(code)\n" + call, nil},
		{"shadowed builtin", "dict=make\n" + opts + add + assign + call, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, root+"/setup.py", "from setuptools import setup\n"+tc.code+"\n")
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

func TestSetupRepeatedGroupReads(t *testing.T) {
	source := "groups={'base':['core']}\nsetup(extras_require={"
	for _, key := range "abcdefghijklmnopqrstuvwxyz" {
		source += "'" + string(key) + "':groups['base'],"
	}
	source += "})"
	got := pythonSetupFragments([]byte(source), strings.Index(source, "("))
	if !slices.Equal(got["extras_require"], []string{"core"}) {
		t.Fatal(got)
	}
}
