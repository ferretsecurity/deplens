package analyze

import (
	"slices"
	"strings"
	"testing"
)

const splitSetupExample = `from setuptools import setup

def select():
    deps = []
    if enabled():
        if unix():
            groups = {"a": ("first==1 | " "second>=2")}
            if optional():
                groups["a"] += " | third"
        else:
            groups = {"b": "fourth==4"}
        key = platform_version()
        if key in groups:
            deps = groups[key].split("|")
    return deps, unused

def metadata():
    requirements = []
    if with_extras():
        more, other = select()
        requirements += more
    return (requirements, tools)

def main():
    (install, build) = metadata()
    setup(install_requires=install)

if __name__ == "__main__":
    main()
`

func TestSetupSplitRequirements(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct{ name, from, to string }{
		{"selected", "", ""},
		{"other return", "return deps, unused", "return unused, deps"},
		{"other argument", "install_requires=install", "install_requires=build"},
		{"other list", "requirements += more", "requirements += other"},
		{"overwritten", "return (requirements", "requirements = []\n    return (requirements"},
		{"list cleared", "return deps,", "deps.clear()\n    return deps,"},
		{"leaked", "key = platform_version()", "leak(groups)\n        key = platform_version()"},
		{"fixed selector", "platform_version()", "'a'"},
		{"wrong guard", "key in groups", "other in groups"},
		{"unused helper", "more, other = select()", "more, other = another()"},
		{"decorator", "def select", "@wrap\ndef select"},
		{"shadowed helper", "def metadata", "select = replaced\ndef metadata"},
		{"wrong separator", "split(\"|\")", "split(',')"},
		{"untrusted suffix", " | third", "-suffix"},
		{"format string", "\"fourth==4\"", "f'fourth=={v}'"},
		{"mutated table", "key = platform_version()", "groups.clear()\n        key = platform_version()"},
		{"dead branch", "if with_extras():", "if False:"},
		{"conditional overwrite", "return deps,", "if enabled():\n        deps = []\n    return deps,"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			src := strings.Replace(splitSetupExample, tc.from, tc.to, 1)
			if tc.from != "" && src == splitSetupExample {
				t.Fatal("missing mutation")
			}
			dir := t.TempDir()
			mustWriteFile(t, dir+"/setup.py", src)
			result, err := Scan(dir, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			var got, want []string
			if tc.from == "" {
				want = []string{"first==1", "fourth==4", "second>=2", "third"}
			}
			for _, s := range result.Sources {
				got = append(got, dependencyNames(s.Dependencies)...)
				if len(s.Dependencies) > 0 && s.Analysis.Extraction != ExtractionPartial {
					t.Fatalf("expected partial analysis: %+v", s)
				}
			}
			slices.Sort(got)
			if !slices.Equal(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
		})
	}
}
