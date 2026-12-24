package analyze

import (
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestPythonCallLiteralCompleteness(t *testing.T) {
	for _, test := range []struct {
		name       string
		args       string
		want       []string
		presence   DependencyPresence
		extraction ExtractionState
	}{
		{"literal", `install_requires=["requests>=2"], extras_require={"test": ["pytest>=8"]}`, []string{"requests>=2", "pytest>=8"}, PresencePresent, ExtractionComplete},
		{"build only", `setup_requires=["wheel>=0.42"]`, []string{"wheel>=0.42"}, PresencePresent, ExtractionComplete},
		{"test only", `tests_require=("pytest",)`, []string{"pytest"}, PresencePresent, ExtractionComplete},
		{"computed tests", `setup_requires=["wheel"], tests_require=load()`, []string{"wheel"}, PresencePresent, ExtractionPartial},
		{"empty list", `install_requires=[]`, nil, PresenceAbsent, ExtractionComplete},
		{"empty dict", `extras_require={}`, nil, PresenceAbsent, ExtractionComplete},
		{"empty extra", `extras_require={"test": []}`, nil, PresenceAbsent, ExtractionComplete},
		{"single and list extras", `extras_require={"docs": "sphinx", "h2": "h2==3.*", "tests": ["pytest"]}`, []string{"sphinx", "h2==3.*", "pytest"}, PresencePresent, ExtractionComplete},
		{"empty string extra", `extras_require={"docs": ""}`, nil, PresenceAbsent, ExtractionComplete},
		{"computed sibling extra", `extras_require={"docs": "sphinx", "test": f"{name}"}`, []string{"sphinx"}, PresencePresent, ExtractionPartial},
		{"multi-line extra", `extras_require={"test": "pytest>=8\ncoverage"}`, nil, PresenceUnknown, ExtractionFailed},
		{"invalid single extra", `extras_require={"test": "pytest coverage"}`, nil, PresenceUnknown, ExtractionFailed},
		{"dynamic only", `install_requires=requirements`, nil, PresenceUnknown, ExtractionFailed},
		{"dynamic with extras", `install_requires=requirements, extras_require={"test": ["pytest>=8"]}`, []string{"pytest>=8"}, PresencePresent, ExtractionPartial},
		{"commented dynamic", "\n# runtime\ninstall_requires=requirements, extras_require={\"test\":[\"pytest>=8\"]}", []string{"pytest>=8"}, PresencePresent, ExtractionPartial},
		{"commented dynamic empty extras", "\n# runtime\ninstall_requires=requirements, extras_require={}", nil, PresenceUnknown, ExtractionFailed},
		{"unpacked empty extras", `extras_require={}, **kwargs`, nil, PresenceUnknown, ExtractionFailed},
		{"unpacked literal extras", `extras_require={"test":["pytest>=8"]}, **kwargs`, []string{"pytest>=8"}, PresencePresent, ExtractionPartial},
		{"comment in literal", "install_requires=[\n# client\n\"requests>=2\"]", []string{"requests>=2"}, PresencePresent, ExtractionComplete},
		{"hash in literal", `install_requires=["requests @ https://example.org/pkg#sha256=abc"]`, []string{"requests @ https://example.org/pkg#sha256=abc"}, PresencePresent, ExtractionComplete},
		{"dynamic extras", `install_requires=["requests>=2"], extras_require=extras`, []string{"requests>=2"}, PresencePresent, ExtractionPartial},
		{"partial list", `install_requires=["requests>=2", dynamic]`, []string{"requests>=2"}, PresencePresent, ExtractionPartial},
		{"partial dict", `extras_require={"test": ["pytest>=8"], "docs": dynamic}`, []string{"pytest>=8"}, PresencePresent, ExtractionPartial},
		{"formatted literal", `install_requires=[f"requests"]`, nil, PresenceUnknown, ExtractionFailed},
		{"bytes literal", `install_requires=[b"requests"]`, nil, PresenceUnknown, ExtractionFailed},
		{"concatenation", `install_requires=["requests" + ">=2"]`, nil, PresenceUnknown, ExtractionFailed},
		{"adjacent strings", `install_requires=["requests" ">=2"]`, nil, PresenceUnknown, ExtractionFailed},
	} {
		t.Run(test.name, func(t *testing.T) {
			rules := mustLoadDefaultRules(t)
			var parser sourceAnalyzer
			for _, detector := range rules.detectors {
				if detector.ID == "python-setup-py" {
					parser = detector.Analyzer
				}
			}
			if parser == nil {
				t.Fatal("missing setup.py analyzer")
			}
			result, err := parser.Analyze("setup.py", []byte("from setuptools import setup\nsetup("+test.args+")\n"))
			if err != nil {
				t.Fatal(err)
			}
			if !result.Recognized || result.Analysis != (SourceAnalysis{Presence: test.presence, Extraction: test.extraction}) {
				t.Fatalf("unexpected analysis: %+v", result)
			}
			if got := dependencyNames(result.Dependencies); !slices.Equal(got, test.want) {
				t.Fatalf("dependencies = %v, want %v", got, test.want)
			}
			if test.extraction == ExtractionPartial || test.extraction == ExtractionFailed {
				if len(result.Diagnostics) == 0 || !strings.Contains(result.Diagnostics[0].Message, "_require") {
					t.Fatalf("missing unresolved keyword: %+v", result.Diagnostics)
				}
			}
			if err := validateSourceAnalyzerResult(result); err != nil {
				t.Fatalf("invalid result: %v", err)
			}
		})
	}
}

func TestSetupPyUnresolvedLocalCollections(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct{ name, src string }{
		{"reassignment", "deps=['old']\ndeps=['new']\nsetup(install_requires=deps)"},
		{"conditional write", "deps=['old']\nif debug:\n    deps=['new']\nsetup(install_requires=deps)"},
		{"alias mutation", "deps=['old']\nalias=deps\nalias.clear()\nsetup(install_requires=deps)"},
		{"dictionary mutation", "deps=['old']\nextras={'a':deps}\nextras['a'].clear()\nsetup(install_requires=deps)"},
		{"forward reference", "extras={'test':dev}\ndev=['pytest']\nsetup(extras_require=extras)"},
		{"function parameter", "deps=['old']\ndef install(deps):\n    setup(install_requires=deps)"},
		{"computed list", "deps=get_reqs()\nsetup(install_requires=deps)"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), "from setuptools import setup, find_packages\n"+tc.src+"\n")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v", result.Sources)
			}
			s := result.Sources[0]
			if len(s.Dependencies) != 0 || s.Analysis.Extraction != ExtractionFailed {
				t.Fatalf("unexpected result: %+v", s)
			}
		})
	}
}

func TestSetupPyStructuredRequirements(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "setup.py"), `from setuptools import setup
setup(
    install_requires=["requests[socks]>=2; python_version < '3.12'", "client @ https://example.org/client.whl"],
    extras_require={"test": ["pytest>=8", dynamic]},
)`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 {
		t.Fatalf("sources: %+v", result.Sources)
	}
	source := result.Sources[0]
	if source.Analysis.Extraction != ExtractionPartial || len(source.Dependencies) != 3 {
		t.Fatalf("unexpected setup.py result: %+v", source)
	}
	runtime, directURL, optional := source.Dependencies[0], source.Dependencies[1], source.Dependencies[2]
	if runtime.Raw != "requests[socks]>=2; python_version < '3.12'" || runtime.Name != "requests" || runtime.VersionConstraint != ">=2" || runtime.Attributes["extras"] != "socks" || runtime.Attributes["marker"] != "python_version < '3.12'" {
		t.Errorf("install requirement: %+v", runtime)
	}
	if directURL.Raw != "client @ https://example.org/client.whl" || directURL.Name != "" || directURL.VersionConstraint != "" {
		t.Errorf("unsupported requirement: %+v", directURL)
	}
	if optional.Raw != "pytest>=8" || optional.Name != "pytest" || optional.VersionConstraint != ">=8" || optional.Scope != "" {
		t.Errorf("extra requirement: %+v", optional)
	}
}

func TestPythonCallCustomExtractionsStayRaw(t *testing.T) {
	for _, tc := range []struct{ module, function, keyword string }{
		{"custom", "setup", "install_requires"},
		{"setuptools", "other", "install_requires"},
		{"setuptools", "setup", "packages"},
	} {
		matcher := pythonCallMatcher{module: tc.module, function: tc.function,
			extract: []pythonCallExtract{{keyword: tc.keyword, literal: pythonLiteralStringList}}}
		deps, unresolved := matcher.extractDependencies(tc.keyword+`=["example"]`, "", 0)
		if len(unresolved) != 0 || len(deps) != 1 || deps[0].Raw != "example" || deps[0].Name != "" {
			t.Errorf("%+v: got %+v, unresolved %v", tc, deps, unresolved)
		}
	}
}

func TestPythonCallCustomDictStringListsRequiresLists(t *testing.T) {
	matcher := pythonCallMatcher{module: "custom", function: "setup",
		extract: []pythonCallExtract{{keyword: "extras_require", literal: pythonLiteralDictStringList}}}
	deps, unresolved := matcher.extractDependencies(`extras_require={"docs": "sphinx", "test": ["pytest"]}`, "", 0)
	if len(unresolved) != 1 || len(deps) != 1 || deps[0].Raw != "pytest" {
		t.Fatalf("got %+v, unresolved %v", deps, unresolved)
	}
}

func TestSetupPyDictConstructorExtras(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, prefix, extras string
		want                 []string
		state                ExtractionState
	}{
		{"keyword values", "deps=['pytest>=8']", "dict (test=deps, # group\n docs='sphinx', lint=['ruff', 'pytest>=8'])", []string{"pytest>=8", "sphinx", "ruff"}, ExtractionComplete},
		{"empty", "", "dict()", nil, ExtractionComplete},
		{"unresolved value", "", "dict(test=['pytest'], docs=get_docs())", []string{"pytest"}, ExtractionPartial},
		{"positional mapping", "", "dict(mapping, test=['pytest'])", nil, ExtractionFailed},
		{"unpacking", "", "dict(test=['pytest'], **mapping)", nil, ExtractionFailed},
		{"duplicate keyword", "", "dict(test=['old'], test=['new'])", nil, ExtractionFailed},
		{"shadowed constructor", "dict = factory", "dict(test=['ghost'])", nil, ExtractionFailed},
		{"wildcard import", "from custom import *", "dict(test=['ghost'])", nil, ExtractionFailed},
		{"dynamic namespace", "exec(code)", "dict(test=['ghost'])", nil, ExtractionFailed},
		{"qualified constructor", "", "custom.dict(test=['ghost'])", nil, ExtractionFailed},
		{"different constructor", "", "dict_factory(test=['ghost'])", nil, ExtractionFailed},
		{"dict prefixed binding", "dict_extras={'test':['pytest']}", "dict_extras", []string{"pytest"}, ExtractionComplete},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), "from setuptools import setup\n"+tc.prefix+"\nsetup(extras_require="+tc.extras+")\n")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Analysis.Extraction != tc.state || !slices.Equal(dependencyNames(source.Dependencies), tc.want) {
				t.Fatalf("got %+v, want %s and %v", source, tc.state, tc.want)
			}
		})
	}
}

func TestSetupPyAddsExtraGroups(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const initial = "from setuptools import setup\nruntime = ['click']\ngroups = {'docs': ['sphinx']}\n"
	const additions = "groups['test'] = groups['docs'] + ['pytest>=8']\ngroups['dev'] = (groups['test'] + groups['docs'] + ['ruff'])\n"
	const call = "setup(install_requires=runtime, extras_require=groups)\n"
	for _, tc := range []struct {
		name, body string
		want       []string
		state      ExtractionState
	}{
		{"module", additions + call, []string{"click", "sphinx", "pytest>=8", "ruff"}, ExtractionComplete},
		{"main guard", additions + "if __name__ == '__main__':\n    " + call, []string{"click", "sphinx", "pytest>=8", "ruff"}, ExtractionComplete},
		{"partial sibling", additions + "setup(install_requires=read_file(), extras_require=groups)", []string{"sphinx", "pytest>=8", "ruff"}, ExtractionPartial},
		{"overwritten group", additions + "groups['docs'] = ['new']\n" + call, []string{"click"}, ExtractionPartial},
		{"computed key", additions + "groups[key] = []\n" + call, []string{"click"}, ExtractionPartial},
		{"unknown group", "groups['dev'] = groups['future'] + ['ruff']\n" + call, []string{"click"}, ExtractionPartial},
		{"tuple subscript", "groups['dev'] = groups['docs',] + ['ruff']\n" + call, []string{"click"}, ExtractionPartial},
		{"ambiguous alias", additions + "alias = groups['docs']\nalias.clear()\n" + call, []string{"click"}, ExtractionPartial},
		{"conditional write", additions + "if debug:\n    groups['test'] = []\n" + call, []string{"click"}, ExtractionPartial},
		{"dynamic namespace", additions + "globals()['groups'].clear()\n" + call, []string{"click"}, ExtractionPartial},
		{"call argument mutation", additions + "setup(name=groups.pop('docs'), install_requires=runtime, extras_require=groups)", []string{"click"}, ExtractionPartial},
		{"write inside guard", additions + "if __name__ == '__main__':\n    groups.clear()\n    " + call, nil, ExtractionFailed},
		{"other scope", additions + "def run(groups):\n    " + call, nil, ExtractionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), initial+tc.body)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Analysis.Extraction != tc.state || !slices.Equal(dependencyNames(source.Dependencies), tc.want) {
				t.Fatalf("got %+v, want %s and %v", source, tc.state, tc.want)
			}
		})
	}
}

func TestSetupPyCombinesExtraGroups(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const init = "options = {'docs': ['sphinx>=7'], 'test': ['pytest', 'sphinx>=7']}\n"
	const merge = "collected = []\nfor packages in options.values():\n    collected.extend(packages)\noptions['bundle'] = collected\n"
	const setup = "setup(install_requires=['core'], extras_require=options)\n"

	for _, tc := range []struct {
		name, code string
		complete   bool
	}{
		{"fresh list with renamed variables", init + merge + setup, true},
		{"version loaded into separate namespace", "namespace = {}\nexec(code, None, namespace)\n" + init + merge + setup, true},
		{"commented loop", init + strings.Replace(merge, "    collected.extend", "    # each value is a list\n    collected.extend", 1) + "# metadata\n" + setup, true},
		{"additional dependency", init + strings.Replace(merge, "collected = []", "collected = ['new']", 1) + setup, false},
		{"annotated initializer", init + strings.Replace(merge, "collected = []", "collected: list", 1) + setup, false},
		{"other values", init + strings.Replace(merge, "options.values()", "other.values()", 1) + setup, false},
		{"transformed list", init + strings.Replace(merge, "extend(packages)", "extend(transform(packages))", 1) + setup, false},
		{"extra body statement", init + strings.Replace(merge, "    collected.extend", "    packages.clear()\n    collected.extend", 1) + setup, false},
		{"else clause", init + strings.Replace(merge, "options['bundle']", "else:\n    collected.append('more')\noptions['bundle']", 1) + setup, false},
		{"overwritten key", init + strings.Replace(merge, "'bundle'", "'docs'", 1) + setup, false},
		{"unscoped exec", "exec(code)\n" + init + merge + setup, false},
		{"deferred namespace write", "def later():\n    globals()['options'].clear()\n" + init + merge + strings.Replace(setup, "setup(", "setup(name=later(), ", 1), false},
		{"new namespace write", init + "exec(code)\n" + merge + setup, false},
		{"changed list after loop", init + merge + "collected.append('more')\n" + setup, false},
		{"changed loop variable", init + merge + "packages.clear()\n" + setup, false},
		{"aliased names", init + strings.ReplaceAll(merge, "packages", "collected") + setup, false},
		{"escaped list in setup argument", init + merge + strings.Replace(setup, "setup(", "setup(name=collected.pop(), ", 1), false},
		{"earlier callback mutates loop variable", "def later():\n    packages.clear()\n" + init + merge + strings.Replace(setup, "setup(", "setup(name=later(), ", 1), false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), "from setuptools import setup\n"+tc.code)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			want, state := []string{"core"}, ExtractionPartial
			if tc.complete {
				want, state = []string{"core", "sphinx>=7", "pytest"}, ExtractionComplete
			}
			if !slices.Equal(dependencyNames(source.Dependencies), want) || source.Analysis.Extraction != state {
				t.Fatalf("got %+v, want %v and %s", source, want, state)
			}
		})
	}
}

func TestSetupPyParenthesizedImport(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	const imported = "from setuptools import (\n    find_packages,\n    setup as declare,  # package metadata\n)\n"
	const call = "declare(install_requires=['core>=2'], extras_require={'test': ['pytest']})"
	for _, tc := range []struct {
		name, source string
		want         bool
	}{
		{"multiline", "from setuptools import (\n setup,\n find_packages,\n)\n" + strings.Replace(call, "declare(", "setup(", 1), true},
		{"aliased", imported + call, true},
		{"single line", "from setuptools import (setup as declare)\n" + call, true},
		{"main guard", imported + "if __name__ == '__main__':\n    " + call, true},
		{"call before import", call + "\n" + imported, false},
		{"different module", strings.Replace(imported, "setuptools", "custom", 1) + call, false},
		{"relative import", strings.Replace(imported, "setuptools", ".setuptools", 1) + call, false},
		{"different receiver", imported + "custom." + call, false},
		{"call in text", imported + "description = \"" + call + "\"", false},
		{"import in text", "description = \"\"\"" + imported + "\"\"\"\n" + call, false},
		{"rebound alias", imported + "declare = other\n" + call, false},
		{"wildcard import", imported + "from other import *\n" + call, false},
		{"shadowed parameter", imported + "def run(declare):\n    " + call, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), tc.source)
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			if !tc.want && len(result.Sources) == 0 {
				return
			}
			if !tc.want || len(result.Sources) != 1 {
				t.Fatalf("sources: %+v", result.Sources)
			}
			source := result.Sources[0]
			if source.Analysis.Extraction != ExtractionComplete || !slices.Equal(dependencyNames(source.Dependencies), []string{"core>=2", "pytest"}) {
				t.Fatalf("unexpected result: %+v", source)
			}
		})
	}
}

func TestSetupPySequenceBindings(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		name, body string
		want       []string
		state      ExtractionState
	}{
		{"tuple", "setup(install_requires=('click',))", []string{"click"}, ExtractionComplete},
		{"tuple constructor extra", "setup(extras_require=dict(test=('click',)))", []string{"click"}, ExtractionComplete},
		{"bound tuple constructor extra", "deps=('click',)\nsetup(extras_require=dict(test=deps))", []string{"click"}, ExtractionComplete},
		{"partial tuple constructor extra", "setup(extras_require=dict(test=('click', dynamic)))", []string{"click"}, ExtractionPartial},
		{"unparenthesized tuple", "deps='click', 'pytest'\nsetup(install_requires=deps)", []string{"click", "pytest"}, ExtractionComplete},
		{"single unparenthesized tuple", "deps='click',\nsetup(extras_require=dict(test=deps))", []string{"click"}, ExtractionComplete},
		{"mutated tuple binding", "deps='click',\ndeps=other\nsetup(extras_require=dict(test=deps))", nil, ExtractionFailed},
		{"whitespace list conversion", "deps={'click'}\nsetup(install_requires=list (deps))", []string{"click"}, ExtractionComplete},
		{"whitespace list extra", "deps={'click'}\nsetup(extras_require={'test':list (deps)})", []string{"click"}, ExtractionComplete},
		{"stored whitespace conversion", "deps={'click'}\nextras={'test':list (deps)}\ndeps={'new'}\nsetup(extras_require=extras)", nil, ExtractionFailed},
		{"shadowed whitespace conversion", "deps={'click'}\nlist=custom\nsetup(install_requires=list (deps))", nil, ExtractionFailed},
		{"set alias", "deps={'click'}\nalias=deps\nsetup(install_requires=list(alias))", []string{"click"}, ExtractionComplete},
		{"set alias read", "deps={'click'}\nalias=deps\nother=alias.union({'ignored'})\nsetup(install_requires=list(alias))", []string{"click"}, ExtractionComplete},
		{"set alias chain union", "deps={'click'}\nalias=deps\nother=alias\nsetup(install_requires=list(other | alias))", []string{"click"}, ExtractionComplete},
		{"set alias source mutation", "deps={'click'}\nalias=deps\ndeps.clear()\nsetup(install_requires=list(alias))", nil, ExtractionFailed},
		{"mixed tuple", "setup(install_requires=('click', resolve()))", []string{"click"}, ExtractionPartial},
		{"grouped scalar", "setup(install_requires=('click'))", nil, ExtractionFailed},
		{"guard", "deps=('click',)\nif __name__=='__main__':\n    setup(install_requires=deps)", []string{"click"}, ExtractionComplete},
		{"list of set", "deps={'click', dynamic}\nsetup(install_requires=list(deps))", []string{"click"}, ExtractionPartial},
		{"set read", "deps={'click'}\nother=deps.union({'ignored'})\nsetup(install_requires=list(deps))", []string{"click"}, ExtractionComplete},
		{"set mutation", "deps={'click'}\ndeps.clear()\nsetup(install_requires=list(deps))", nil, ExtractionFailed},
		{"shadowed", "deps={'click'}\nlist=custom\nsetup(install_requires=list(deps))", nil, ExtractionFailed},
		{"dynamic namespace", "deps={'click'}\nexec(code)\nsetup(install_requires=list(deps))", nil, ExtractionFailed},
		{"separate namespace", "meta={}\nexec(code,meta)\ndeps={'click'}\nsetup(install_requires=list(deps))", []string{"click"}, ExtractionComplete},
		{"dict", "deps={'click':1}\nsetup(install_requires=list(deps))", nil, ExtractionFailed},
		{"alias mutation", "deps={'click'}\nother=deps\nother.pop()\nsetup(install_requires=list(deps))", nil, ExtractionFailed},
		{"mixed operands", "deps={'click'}\nother=['test']\nsetup(install_requires=list(deps|other))", nil, ExtractionFailed},
		{"late binding", "extras={'test':list(deps)}\ndeps={'fake'}\nsetup(extras_require=extras)", nil, ExtractionFailed},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "setup.py"), "from setuptools import setup\n"+tc.body+"\n")
			result, err := Scan(root, nil, rules)
			if err != nil {
				t.Fatal(err)
			}
			s := sourceForPath(t, result, "setup.py")
			if s.Analysis.Extraction != tc.state || !slices.Equal(dependencyNames(s.Dependencies), tc.want) {
				t.Fatalf("%+v", s)
			}
		})
	}
}

func TestSetupPyTestRequirementsSharedWithExtras(t *testing.T) {
	for _, tc := range []struct {
		update string
		count  int
	}{
		{"extras.update({'other':['other']})", 1},
		{"extras.update({'test': checks.append('later')})", 0},
		{"extras.update({})\nextras['test'].append('later')", 0},
	} {
		src := "from setuptools import setup\nchecks=['pytest>=8']\nextras={'test':checks}\n" + tc.update + "\nsetup(extras_require=extras, tests_require=checks)"
		for _, detector := range mustLoadDefaultRules(t).detectors {
			if detector.ID != "python-setup-py" {
				continue
			}
			result, err := detector.Analyzer.Analyze("setup.py", []byte(src))
			if err != nil || len(result.Dependencies) != tc.count {
				t.Fatal(tc, result, err)
			}
			if tc.count == 1 && (result.Dependencies[0].Name != "pytest" || result.Analysis.Extraction != ExtractionPartial) {
				t.Fatal(result)
			}
		}
	}
}
