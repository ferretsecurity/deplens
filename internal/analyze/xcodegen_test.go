package analyze

import "testing"

func TestXcodeGenRequirements(t *testing.T) {
	const header = "name: App\ntargets: {}\npackages:\n  Kit: {url: https://example.org/kit.git, "
	for _, tc := range []struct{ input, key, want string }{
		{"minVersion: 1.0, maxVersion: 2.0", "range", "1.0 - 2.0"},
		{"from: 1.2.3", "from", "1.2.3"},
		{"revision: abc123", "revision", "abc123"},
		{"branch: release/main", "branch", "release/main"},
		{"minorVersion: 0.9", "minorVersion", "0.9"},
		{"majorVersion: 3", "majorVersion", "3"},
	} {
		got, err := (xcodeGenParser{}).Analyze("project.yml", []byte(header+tc.input+"}"))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatal(tc, got, err)
		}
		d := got.Dependencies[0]
		if d.Attributes["requirement"] != tc.key || d.VersionConstraint != tc.want || d.Raw != "Kit@"+tc.want {
			t.Fatal(tc, d)
		}
	}
	for _, extra := range []string{"path: ../wrong", "branch: main, from: 1", "revision: $(REV)", "from: true", "from: [1,2]"} {
		got, err := (xcodeGenParser{}).Analyze("project.yml", []byte(header+extra+"}"))
		if err != nil || len(got.Dependencies) != 0 {
			t.Fatal(extra, got, err)
		}
	}
}
