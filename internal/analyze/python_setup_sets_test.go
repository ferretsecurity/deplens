package analyze

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestSetupPyRequirementSets(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/python/setup-set-groups", nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "setup.py")
	names := dependencyNames(s.Dependencies)
	slices.Sort(names)
	if s.Analysis.Extraction != ExtractionPartial || !slices.Equal(names, []string{"click==8.1.7", "httpx>=0.27", "pytest>=8", "sqlalchemy>=2"}) {
		t.Fatalf("%+v", s)
	}
	if d := dependencyByName(t, s.Dependencies, "click"); d.Raw != "click==8.1.7" || d.VersionConstraint != "==8.1.7" {
		t.Fatal(d)
	}
}

func TestSetupPySetExpressionBoundaries(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const groups = "groups={'test':{'click'}}\n"
	const mapping = "**{k:list(v) for k,v in groups.items()}"
	for _, tc := range []struct {
		name, body string
		want       []string
	}{
		{"union", "a={'click'}\nb=(a|{'pytest'})\nsetup(install_requires=list(b))", []string{"click", "pytest"}},
		{"lookup", groups + "setup(install_requires=list(groups['test']))", []string{"click"}},
		{"splat", groups + "a={*groups['test']}\nsetup(install_requires=list(a))", []string{"click"}},
		{"partial", "a={'click', dynamic()}\nb={*a}\nsetup(install_requires=list(b))", []string{"click"}},
		{"shadowed", groups + "list=custom\nsetup(extras_require={" + mapping + "})", nil},
		{"filtered", groups + "setup(extras_require={**{k:list(v) for k,v in groups.items() if active(k)}})", nil},
		{"overwritten", groups + "setup(extras_require={" + mapping + ",'test':[]})", nil},
		{"mutated", groups + "groups['test'].clear()\nsetup(extras_require={" + mapping + "})", nil},
		{"alias", groups + "g=groups\ng.clear()\nsetup(extras_require={" + mapping + "})", nil},
		{"mutated member", groups + "other=groups['test']\nother.clear()\nsetup(extras_require={" + mapping + "})", nil},
		{"invalid then valid", "a={'click'}\nb=a | unknown\nsetup(extras_require={'bad':list(b),'good':list({*a})})", []string{"click"}},
		{"wrong variable", groups + "setup(extras_require={**{k:list(z) for k,v in groups.items()}})", nil},
		{"duplicate", "groups={'test':{'click'},'test':set()}\nsetup(extras_require={" + mapping + "})", nil},
		{"late definition", "a={pins['x']}\npins={'x':'click'}\nsetup(install_requires=list(a))", nil},
		{"invalid union", "a={'click'}\nb=(a | custom)\nsetup(install_requires=list(b))", nil},
		{"rebound", "a={'click'}\na=other\nb={*a}\nsetup(install_requires=list(b))", nil},
		{"unreachable", groups + "setup(extras_require={'test':list(unknown)})", nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			mustWriteFile(t, filepath.Join(dir, "setup.py"), "from setuptools import setup\n"+tc.body+"\n")
			result, err := Scan(dir, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			s := sourceForPath(t, result, "setup.py")
			if !slices.Equal(dependencyNames(s.Dependencies), tc.want) {
				t.Fatalf("%+v", s)
			}
		})
	}
}
