package analyze

import "testing"

func TestScalafmtVersion(t *testing.T) {
	for _, text := range []string{"version=3.0.1 # pinned", `"version": "3.0.1" // selected`, `rewrite {
  rules = ["# }", "// ["]
  version = 9.0.0
}
version = "3.0.1",`} {
		got, err := (scalafmtParser{}).Analyze("", []byte(text))
		if err != nil || len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != "3.0.1" {
			t.Fatal(text, got, err)
		}
	}
	for _, text := range []string{"# version = 3.0.1", "other {\nversion = 3.0.1\n}", "x = [\nversion=3.0.1\n]", "version=3.0.1\nversion=2.1.0", "version=3.0.1\nversion=\u0024{v}", "version=3.0.1\nx=[}", `x = """
version=3.0.1
"""`, `version = "3.0.1`, "version=3.0.1 other"} {
		got, err := (scalafmtParser{}).Analyze("", []byte(text))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(text, got, err)
		}
	}
}
