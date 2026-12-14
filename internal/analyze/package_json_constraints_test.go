package analyze

import "testing"

func TestReplacementPackageName(t *testing.T) {
	for _, tc := range []struct{ group, selector, want string }{
		{"resolutions", "**/@team/lib", "@team/lib"},
		{"resolutions", "@scope/parent/child@npm:^2", "child"},
		{"resolutions", "**/*", ""},
		{"pnpm.overrides", "foo@>=1.0.0 <2.0.0", "foo"},
		{"pnpm.overrides", "foo@>1", "foo"},
		{"pnpm.overrides", "foo@2>@scope/bar@<4", "@scope/bar"},
		{"pnpm.overrides", "foo@", ""},
	} {
		if got := replacementPackageName(tc.group, tc.selector); got != tc.want {
			t.Errorf("%q: got %q want %q", tc.selector, got, tc.want)
		}
	}
}

func TestPackageJSONConstraintDiagnostics(t *testing.T) {
	got, err := (packageJSONParser{}).Analyze("package.json", []byte(`{"engines":{"node":true,"custom":"2"},"resolutions":{"lib":"npm:other@1.2.3","bad":false},"pnpm":{"overrides":{"removed":"-"}}}`))
	if err != nil || len(got.Diagnostics) != 2 || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	dep := got.Dependencies[0]
	if dep.Name != "other" || dep.Attributes["declared_name"] != "lib" || dep.SourceGroup != "resolutions" {
		t.Fatalf("%+v", dep)
	}
}
