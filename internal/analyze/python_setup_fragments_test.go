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
		{"unknown group", "groups={'a':['bad']}\nsetup(install_requires=groups['other'])", false},
		{"dynamic group", "groups={'a':['bad']}\nsetup(install_requires=groups[key])", false},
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

func TestSetupFormattedRequirements(t *testing.T) {
	result, err := Scan("../../testdata/python/setup-formatted", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	src := sourceForPath(t, result, "setup.py")
	if len(src.Dependencies) != 5 || src.Analysis.Extraction != ExtractionPartial || len(src.Diagnostics) == 0 {
		t.Fatal(src)
	}
	if d := dependencyByName(t, src.Dependencies, "click"); d.VersionConstraint != ">=8" {
		t.Fatal(d)
	}
	for _, tc := range []struct {
		name, raw, group string
		scope            DependencyScope
	}{
		{"sphinx", `f"sphinx[docs]>={minimum},<{maximum}"`, "", ""},
		{"wheel", `"wheel=={}".format(version)`, "setup_requires", ScopeBuild},
		{"pytest", `"pytest>=%s" % release`, "tests_require", ScopeTest},
	} {
		d := dependencyByName(t, src.Dependencies, tc.name)
		if d.Raw != tc.raw || d.VersionConstraint != "" || d.VERS != "" || d.Scope != tc.scope || d.SourceGroup != tc.group {
			t.Fatal(d)
		}
	}
	if d := dependencyByName(t, src.Dependencies, "sphinx"); d.Attributes["extras"] != "docs" {
		t.Fatal(d)
	}
}

func TestSetupHelperGuards(t *testing.T) {
	const call = "\nsetup(install_requires=deps())"
	for _, src := range []string{
		"def deps(): return ['ghost']\ndeps = other",
		"def deps(): return ['ghost']\ndef deps(): return []",
		"async def deps(): return ['ghost']",
		"@replace\ndef deps(): return ['ghost']",
		"def deps(x): return ['ghost']",
		"def deps():\n    return []\n    return ['ghost']",
		"def deps():\n    yield 'other'\n    return ['ghost']",
		"def deps():\n    if True: return []\n    return ['ghost']",
		"def deps():\n    if check(): return []\n    else: return []\n    return ['ghost']",
	} {
		dir := t.TempDir()
		mustWriteFile(t, dir+"/setup.py", "from setuptools import setup\n"+src+call+"\n")
		result, err := Scan(dir, nil, mustLoadDefaultRules(t))
		if err != nil {
			t.Fatal(err)
		}
		if s := sourceForPath(t, result, "setup.py"); len(s.Dependencies) != 0 {
			t.Fatalf("%s: %+v", src, s.Dependencies)
		}
	}
}

func TestPythonFormattedRequirement(t *testing.T) {
	for _, tc := range []struct{ expr, want string }{
		{`'a>={version}'.format(version=info.VERSION)`, "a"},
		{`"client[cli]=={}".format(get_version())`, "client[cli]"},
		{`f"app=={v}"`, "app"},
		{`f"app-{suffix}=={v}"`, ""},
		{`f"app{v}"`, ""},
		{`"app=={v}".format(other=v)`, ""},
		{`"app=={}".format(v) + suffix`, ""},
		{`"app==%s" % v if enabled else other`, ""},
		{`"app==%s" % (x + y)`, ""},
		{`f"app @ {url}"`, ""},
	} {
		if got := pythonFormattedRequirement(tc.expr); got != tc.want {
			t.Errorf("%s: %q", tc.expr, got)
		}
	}
}

func TestSetupGroupSelections(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	src := scanPythonSource(t, "../../testdata/python/setup-groups", "python-setup-py")
	names := dependencyNames(src.Dependencies)
	slices.Sort(names)
	if !slices.Equal(names, []string{"core==2", "http"}) || src.Analysis.Extraction != ExtractionPartial {
		t.Fatal(src)
	}
	for _, expr := range []string{"groups['base'].clear()", "groups['base']=['new']", "groups={}", "alias=groups", "a=groups['base']\na.clear()", "groups.update(other)", "use(groups['base'])"} {
		root := t.TempDir()
		mustWriteFile(t, root+"/setup.py", "from setuptools import setup\ngroups={'base':['old']}\n"+expr+"\nsetup(install_requires=groups['base'])")
		r, err := Scan(root, nil, rules)
		if err != nil || len(r.Sources) != 1 || len(r.Sources[0].Dependencies) != 0 {
			t.Fatal(expr, r, err)
		}
	}
}
