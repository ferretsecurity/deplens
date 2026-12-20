package analyze

import "testing"

func TestPythonVersionFile(t *testing.T) {
	result, err := (pythonVersionParser{}).Analyze(".python-version", []byte("# interpreter list\r\n3.13t\r\n 3.11.5 \n2.7.16\nsystem\n"))
	if err != nil || len(result.Dependencies) != 3 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatal(result, err)
	}
	for i, want := range []string{"3.13t", "3.11.5", "2.7.16"} {
		d := result.Dependencies[i]
		if d.Name != "python" || d.Raw != want || d.VersionConstraint != want || d.Version != "" || d.SourceGroup != ".python-version" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
			t.Fatal(d)
		}
	}
	for _, raw := range []string{"system", "my-env", "3.12t", "3.10.x", "3.11; echo 1", "3.13 # other", "$PYTHON", "3.12.1.4", "# 3.13", "openui"} {
		result, err := (pythonVersionParser{}).Analyze(".python-version", []byte(raw))
		if err != nil || result.Recognized || len(result.Dependencies) > 0 {
			t.Errorf("%q: %+v %v", raw, result, err)
		}
	}
}
