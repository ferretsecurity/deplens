package analyze

import "testing"

func TestPythonRequirementValidSpecifierSyntax(t *testing.T) {
	for _, raw := range []string{"requests (>=2.0)", "requests [security]>=2.0", "requests>=2.0,", "requests [security] (>=2.0, <3,) ; python_version >= '3.8'"} {
		t.Run(raw, func(t *testing.T) {
			dep, err := parsePythonRequirement(raw)
			if err != nil || dep.Name != "requests" || dep.Raw != raw {
				t.Fatalf("got %+v, %v", dep, err)
			}
			if _, err := parseDevelopmentRequirement(raw); err != nil {
				t.Fatalf("development requirement rejected: %v", err)
			}
		})
	}
	for _, raw := range []string{"requests (>=2.0", "requests >=2.0)", "requests ()", "requests ((>=2.0))", "requests>=2.0,,", "requests (>=banana)", "requests>=2.0, banana", "requests [security,]", "requests (>=2.0); nonsense"} {
		t.Run(raw, func(t *testing.T) {
			if _, err := parseDevelopmentRequirement(raw); err == nil {
				t.Fatal("malformed requirement accepted")
			}
		})
	}
}
