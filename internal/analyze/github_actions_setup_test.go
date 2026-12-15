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

func TestGitHubAdditionalSetupTools(t *testing.T) {
	got, err := (githubActionsActionParser{}).Analyze("action.yml", []byte(`runs:
  using: composite
  steps:
    - uses: golangci/golangci-lint-action@v8
      with: {version: v2.12.2}
    - uses: docker/setup-buildx-action@v3
      with: {version: v0.23.0}
    - uses: goreleaser/goreleaser-action@v6
      with: {version: v2}
    - uses: azure/setup-helm@v4
      with: {version: v3.19.2}
    - uses: gradle/actions/setup-gradle@v4
      with: {gradle-version: 9.4.1}
    - uses: subosito/flutter-action@v2
      with: {flutter-version: 3.32.4}
    - uses: other/setup-helm@v4
      with: {version: 1.0.0}
    - uses: gradle/actions/setup-gradle@v4
      with: {version: 1.0.0}
`))
	if err != nil || len(got.Dependencies) != 14 {
		t.Fatalf("%+v %v", got, err)
	}
	for name, version := range map[string]string{
		"golangci-lint": "v2.12.2", "buildx": "v0.23.0", "goreleaser": "v2",
		"helm": "v3.19.2", "gradle": "9.4.1", "flutter": "3.32.4",
	} {
		d := dependencyByName(t, got.Dependencies, name)
		if d.VersionConstraint != version || d.Raw != name+"@"+version || d.Version != "" || d.Scope != ScopeBuild || d.PackageType != "generic" {
			t.Errorf("%+v", d)
		}
	}
}

func TestGitHubSetupAliasesPreserveConsumerAndScalar(t *testing.T) {
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
version: &version 3.10
inputs: &inputs {python-version: *version}
install: &install
  uses: actions/setup-python@v5
  with: *inputs
commands: &commands
  - uses: other/setup-python@v5
    with: *inputs
  - *install
jobs:
  test:
    steps: *commands
`))
	if err != nil || len(got.Dependencies) != 3 {
		t.Fatalf("%+v, %v", got, err)
	}
	dep := dependencyByName(t, got.Dependencies, "python")
	if dep.VersionConstraint != "3.10" || dep.SourceGroup != "jobs.test.steps[1].with.python-version" {
		t.Errorf("%+v", dep)
	}
}
