package analyze

import "testing"

func TestPNPMWorkspaceReplacements(t *testing.T) {
	got, err := (pnpmWorkspaceParser{}).Analyze("pnpm-workspace.yml", []byte(`overrides:
  foo: 2.10
  gone: "-"
  unsupported: false
catalog:
  unused: 1.0.0
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 1 {
		t.Fatalf("%+v %v", got, err)
	}
	d := got.Dependencies[0]
	if d.Name != "foo" || d.VersionConstraint != "2.10" || d.Relationship != RelationshipInconclusive {
		t.Fatalf("%+v", d)
	}
}
