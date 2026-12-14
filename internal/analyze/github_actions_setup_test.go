package analyze

import "testing"

func TestGitHubCompositeSetupTools(t *testing.T) {
	got, err := (githubActionsActionParser{}).Analyze("action.yml", []byte(`runs:
  using: composite
  steps:
    - uses: actions/setup-python@v5
      with: {python-version: 3.10}
    - uses: other/setup-python@v5
      with: {python-version: "3.11"}
    - uses: actions/setup-node@v4
      with: {node-version: "${{ matrix.node }}"}
    - uses: actions/setup-go@v5
      with: {go-version-file: go.mod}
`))
	if err != nil || len(got.Dependencies) != 5 {
		t.Fatalf("%+v %v", got, err)
	}
	dep := dependencyByName(t, got.Dependencies, "python")
	if dep.VersionConstraint != "3.10" || dep.Version != "" || dep.SourceGroup != "runs.steps[0].with.python-version" || dep.Scope != ScopeBuild {
		t.Fatalf("%+v", dep)
	}
}
