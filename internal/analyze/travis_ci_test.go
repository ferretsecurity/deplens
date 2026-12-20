package analyze

import "testing"

func TestTravisNodeSelectors(t *testing.T) {
	r, err := (travisCIParser{}).Analyze(".travis.yml", []byte(`
node_js: [0.10, "v20.1.0", node, stable, lts/*, "$NODE", false, {}, [17]]
matrix:
  include:
    - node_js: &release 18
jobs:
  include:
    - node_js: *release
  exclude:
    - node_js: 19
env:
  node_js: 21
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"node_js[0]": "0.10", "node_js[1]": "20.1.0", "node_js[2]": "node", "node_js[3]": "stable", "node_js[4]": "lts/*", "matrix.include[0].node_js": "18", "jobs.include[0].node_js": "18"}
	for _, d := range r.Dependencies {
		if d.Name != "node" || d.PackageType != "generic" || d.Scope != ScopeBuild || d.VersionConstraint == "" || d.VersionConstraint != want[d.SourceGroup] {
			t.Fatalf("%+v", d)
		}
		delete(want, d.SourceGroup)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}
