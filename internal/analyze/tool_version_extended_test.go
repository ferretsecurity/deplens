package analyze

import "testing"

func TestRubyAndBazelToolSelectors(t *testing.T) {
	for _, tc := range []struct{ file, raw, version string }{
		{".ruby-version", "ruby-2.0.0-p353", "2.0.0-p353"},
		{".ruby-version", "2.3.1@project_gems", "2.3.1"},
		{".ruby-version", "jruby-9.2.13.0", "jruby-9.2.13.0"},
		{".ruby-version", "2.3.1@", ""},
		{".ruby-version", "2.3.1@../project", ""},
		{".ruby-version", "2.3.1-p", ""},
		{".ruby-version", "9.x", ""},
		{".bazelversion", "9.x", "9.x"},
		{".bazelversion", "9.x.1", ""},
		{".bazelversion", "jruby-9.4", ""},
	} {
		got, err := (toolVersionParser{}).Analyze(tc.file, []byte(tc.raw))
		if err != nil || got.Recognized != (tc.version != "") {
			t.Fatal(tc, got, err)
		}
		if tc.version != "" && (len(got.Dependencies) != 1 || got.Dependencies[0].VersionConstraint != tc.version || got.Dependencies[0].Raw != tc.raw) {
			t.Fatal(tc, got)
		}
	}
}
