package analyze

import "testing"

func TestPyRequirementsPinListPlainRegistryPins(t *testing.T) {
	analyzer := pyRequirementsPinListAnalyzer{}
	result, err := analyzer.Analyze("", []byte("\uFEFF# comment\r\n \t# ignored\\\r\n\r\nwidget == v2.1rc1+CPU # runtime\r\n"))
	if err != nil || !result.Recognized || len(result.Dependencies) != 1 || result.Analysis != completeAnalysis(result.Dependencies) {
		t.Fatalf("got %+v, %v", result, err)
	}
	dep := result.Dependencies[0]
	if dep.Name != "widget" || dep.VersionConstraint != "== v2.1rc1+CPU" || dep.OriginKind != OriginRegistry ||
		dep.Raw != "widget == v2.1rc1+CPU # runtime" || len(dep.Attributes) != 0 {
		t.Fatalf("unexpected dependency: %+v", dep)
	}
}

func TestPyRequirementsPinListChecksEveryPhysicalLine(t *testing.T) {
	analyzer := pyRequirementsPinListAnalyzer{}
	for name, extra := range map[string]string{
		"arbitrary equality":         "other===1.0",
		"bare":                       "other",
		"continuation":               "other==1.0 \\",
		"continuation after comment": "other==1.0 # trailing backslash\\",
		"constraint":                 "--constraint child.txt",
		"directive":                  "-r child.txt",
		"direct reference":           "other @ https://example.invalid/other.whl",
		"extras":                     "other[tls]==1.0",
		"hash":                       "other==1.0 --hash=sha256:0123",
		"indented example":           "    other==1.0",
		"tabbed example":             "\tother==1.0",
		"inline hash":                "other==1.0#comment",
		"json":                       "{\"other\":\"1.0\"}",
		"marker":                     "other==1.0; python_version < '3.12'",
		"multiple clauses":           "other==1.0,!=1.1",
		"parentheses":                "other (==1.0)",
		"range":                      "other>=1.0",
		"shell":                      "pip install other==1.0",
		"toml":                       "other = \"1.0\"",
		"unknown option":             "--extra-index-url https://example.invalid",
		"invalid name":               "_other==1.0",
		"invalid version":            "other==1.0-yolo",
		"invalid UTF-8":              "#\xff",
		"null":                       "#\x00",
		"wildcard":                   "other==1.*",
		"yaml":                       "other: 1.0",
		"carriage return":            "# comment\rbad line",
		"line separator":             "# comment\u2028bad line",
	} {
		t.Run(name, func(t *testing.T) {
			result, err := analyzer.Analyze("", []byte("widget==1\n"+extra+"\nvalid==2\n"))
			if err != nil || result.Recognized || len(result.Dependencies) != 0 {
				t.Fatalf("got %+v, %v", result, err)
			}
		})
	}
	result, err := analyzer.Analyze("", []byte(" \n# no pins\n"))
	if err != nil || result.Recognized {
		t.Fatalf("got %+v, %v", result, err)
	}
}
