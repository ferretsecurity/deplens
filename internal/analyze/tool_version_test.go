package analyze

import "testing"

func TestToolVersionFile(t *testing.T) {
	for _, tc := range []struct{ file, raw, name, version string }{
		{".nvmrc", "v22.4.0", "node", "22.4.0"},
		{".node-version", "20", "node", "20"},
		{".nvmrc", "lts/*", "node", "lts/*"},
		{".nvmrc", "lts/Iron", "node", "lts/Iron"},
		{".nvmrc", "stable", "node", "stable"},
		{".nvmrc", "node", "node", "node"},
		{".node-version", "20.x", "node", "20.x"},
		{".node-version", "v22.1.0-rc.1", "node", "22.1.0-rc.1"},
		{".ruby-version", "ruby-3.3.2", "ruby", "3.3.2"},
		{".bun-version", "1.2", "bun", "1.2"},
		{".terraform-version", "1.9.4", "hashicorp/terraform", "1.9.4"},
		{".bazelversion", "7.3.2", "bazelbuild/bazel", "7.3.2"},
	} {
		r, err := (toolVersionParser{}).Analyze("dir/"+tc.file, []byte("# comment\r\n "+tc.raw+" \r\n"))
		if err != nil || !r.Recognized || len(r.Dependencies) != 1 {
			t.Fatalf("%s: %+v %v", tc.file, r, err)
		}
		d := r.Dependencies[0]
		if d.Name != tc.name || d.VersionConstraint != tc.version || d.Raw != tc.raw || d.SourceGroup != tc.file || d.Scope != ScopeBuild ||
			d.PackageType != "generic" || d.Relationship != RelationshipDirect || d.Version != "" {
			t.Errorf("%s: %+v", tc.file, d)
		}
	}
}

func TestToolVersionRejectsAmbiguousSelectors(t *testing.T) {
	for _, value := range []string{"", "# 20", "$NODE_VERSION", "20\n22", "20.x.1", "lts/../../path", "lts/", "vlts/iron", "stable-next", "1.2.3.4", "ruby-2.0", "v", "22 # notes", "1.2.3; echo no"} {
		r, err := (toolVersionParser{}).Analyze(".nvmrc", []byte(value))
		if err != nil || r.Recognized || len(r.Dependencies) != 0 {
			t.Errorf("%q: %+v %v", value, r, err)
		}
	}
}

func TestNodeSelectorsOnlyInNodeFiles(t *testing.T) {
	for _, raw := range []string{"lts/*", "stable", "node", "20.x", "22.1.0-rc.1"} {
		r, err := (toolVersionParser{}).Analyze(".bun-version", []byte(raw))
		if err != nil || r.Recognized {
			t.Errorf("%q: %+v %v", raw, r, err)
		}
	}
}
