package analyze

import "testing"

func TestGalaxyRequirements(t *testing.T) {
	got, err := (ansibleParser{}).Analyze("requirements.yml", []byte(`
roles:
 - src: example.web
   name: alias
   version: 2.10
 - src: https://example.org/a.git
   name: example.wrong
   scm: git
collections:
 - community.general
 - name: example.local
   type: dir
 - name: example.template
   version: "{{ version }}"
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	role, c := got.Dependencies[0], got.Dependencies[1]
	if role.Name != "example.web" || role.VersionConstraint != "2.10" || role.SourceGroup != "roles" || c.Name != "community.general" || c.SourceGroup != "collections" {
		t.Fatalf("%+v", got)
	}
	unrelated, err := (ansibleParser{}).Analyze("galaxy.yml", []byte("dependencies: {example.wrong: 1}"))
	if err != nil || unrelated.Recognized {
		t.Fatalf("%+v %v", unrelated, err)
	}
}
