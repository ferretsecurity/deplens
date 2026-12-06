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
		{"empty list", `install_requires=[]`, nil, PresenceAbsent, ExtractionComplete},
		{"empty dict", `extras_require={}`, nil, PresenceAbsent, ExtractionComplete},
		{"empty extra", `extras_require={"test": []}`, nil, PresenceAbsent, ExtractionComplete},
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
