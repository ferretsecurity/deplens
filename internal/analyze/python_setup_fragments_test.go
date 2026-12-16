package analyze

import (
	"slices"
	"testing"
)

func TestSetupFragments(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/python/setup-fragments", nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	src := sourceForPath(t, result, "setup.py")
	names := dependencyNames(src.Dependencies)
	slices.Sort(names)
	if !slices.Equal(names, []string{"httpx>=0.27", "pytest==8.3.2", "sphinx"}) || src.Analysis.Extraction != ExtractionPartial || len(src.Diagnostics) == 0 {
		t.Fatalf("%+v", src)
	}
	for _, dep := range src.Dependencies {
		if dep.Name == "pytest" && (dep.Scope != ScopeTest || dep.SourceGroup != "tests_require") {
			t.Fatalf("%+v", dep)
		}
	}
}

func TestSetupFragmentBindings(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, src string
		want      bool
	}{
		{"grouped", "setup(install_requires=(['ok']))", true},
		{"sum", "setup(install_requires=['ok'] + dynamic)", true},
		{"conditional append", "deps=['ok']\nif flag:\n    deps.append('conditional')\nsetup(install_requires=deps)", true},
		{"local main", "def main():\n    deps=['ok']\n    setup(install_requires=deps)\nif __name__=='__main__':\n    main()", true},
		{"try", "try:\n    deps=['ok']\n    setup(install_requires=deps)\nfinally:\n    cleanup()", true},
		{"dict", "opts=dict(install_requires=['ok'])\nsetup(**opts)", true},
		{"continuation", "deps=\\\n ['ok']\nopts={'install_requires':deps}\nsetup(**opts)", true},
		{"unused function", "def main():\n    deps=['bad']\n    setup(install_requires=deps)", false},
		{"mutated test list", "deps=['bad']\ndeps.append('more')\nsetup(tests_require=deps)", false},
		{"mutated build list", "deps=['bad']\ndeps.append('more')\nsetup(setup_requires=deps)", false},
		{"unknown option", "opts={'description':['bad']}\nsetup(**opts)", false},
		{"alias", "deps=['bad']\nopts={'install_requires':deps}\ndeps.clear()\nsetup(**opts)", false},
		{"replaced", "opts={'install_requires':['bad']}\nopts['install_requires']=[]\nsetup(**opts)", false},
		{"duplicate", "setup(**{'install_requires':['bad'],'install_requires':[]})", false},
		{"unpacking", "setup(**{'install_requires':['bad'], **more})", false},
		{"shadow", "dict=make\nopts=dict(install_requires=['bad'])\nsetup(**opts)", false},
		{"conditional", "deps=['bad']\nif debug:\n    deps.clear()\nsetup(install_requires=deps + other)", false},
		{"comprehension", "setup(install_requires=[x for x in ['bad']] + dynamic)", false},
		{"namespace", "deps=['bad']\nexec(code)\nsetup(install_requires=deps + other)", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, root+"/setup.py", "from setuptools import setup\n"+tc.src+"\n")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, s := range result.Sources {
				got = append(got, dependencyNames(s.Dependencies)...)
			}
			if tc.want && !slices.Equal(got, []string{"ok"}) || !tc.want && len(got) != 0 {
				t.Fatalf("dependencies %v", got)
			}
		})
	}
}
