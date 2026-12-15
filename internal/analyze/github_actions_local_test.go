package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanLocalSetupForwarding(t *testing.T) {
	const workflow = `jobs:
  test:
    steps:
      - uses: ./.github/actions/runtime
        with: {node-version: 22, python-version: 3.10}
      - uses: ./.github/actions/runtime
        with: {node-version: "${{ inputs.node }}"}
      - uses: ./.github/actions/ignored
        with: {node-version: 21}
`
	const action = `inputs:
  node-version: {required: true}
runs:
  using: composite
  steps:
    - uses: actions/setup-node@v4
      with: {node-version: "${{ inputs.node-version }}"}
`
	root := t.TempDir()
	write := func(name, body string) { mustWriteFile(t, filepath.Join(root, name), body) }
	for _, project := range []string{"good", "other", "missing", "wrong", "undeclared", "ambiguous"} {
		write(project+"/.github/workflows/test.yml", workflow)
	}
	write("good/.github/actions/runtime/action.yaml", action)
	write("good/.github/actions/ignored/action.yml", action)
	write("other/.github/actions/runtime/action.yml", strings.Replace(action, "actions/setup-node", "other/setup-node", 1))
	write("wrong/.github/actions/runtime/action.yml", strings.Replace(action, "inputs.node-version", "inputs.other", 1))
	write("undeclared/.github/actions/runtime/action.yml", strings.Replace(action, "node-version: {required: true}", "different: {}", 1))
	write("ambiguous/.github/actions/runtime/action.yml", action)
	write("ambiguous/.github/actions/runtime/action.yaml", action)
	result, err := Scan(root, []string{"ignored"}, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"good", "other", "missing", "wrong", "undeclared", "ambiguous"} {
		source := sourceForPath(t, result, project+"/.github/workflows/test.yml")
		var tools []DependencyReference
		for _, d := range source.Dependencies {
			if d.Scope == ScopeBuild {
				tools = append(tools, d)
			}
		}
		if project == "good" {
			if len(tools) != 1 || tools[0].Raw != "node@22" || tools[0].SourceGroup != "jobs.test.steps[0].with.node-version" {
				t.Errorf("%+v", source)
			}
		} else if len(tools) != 0 {
			t.Errorf("%s: %+v", project, tools)
		}
	}
}

func TestScanForwardedJDK(t *testing.T) {
	root := t.TempDir()
	const action = `inputs: {java-version: {required: true}}
runs:
  using: composite
  steps:
    - uses: actions/setup-java@v5
      with:
        java-version: ${{ inputs.java-version }}
`
	for name, pkg := range map[string]string{"jdk": "jdk", "jre": "jre", "dynamic": "${{ inputs.package }}"} {
		mustWriteFile(t, filepath.Join(root, ".github/actions", name, "action.yml"), action+"        java-package: "+pkg+"\n")
	}
	mustWriteFile(t, filepath.Join(root, ".github/workflows/test.yml"), `jobs:
  build:
    steps:
      - uses: ./.github/actions/jdk
        with: {java-version: 17}
      - uses: ./.github/actions/jre
        with: {java-version: 21}
      - uses: ./.github/actions/dynamic
        with: {java-version: 25}
`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, ".github/workflows/test.yml")
	if len(s.Dependencies) != 4 || dependencyByName(t, s.Dependencies, "java").VersionConstraint != "17" {
		t.Errorf("%+v", s)
	}
}

func TestWorkflowStepListForwarding(t *testing.T) {
	const caller = `jobs:
  check:
    uses: ./.github/workflows/shared.yml
    with:
      steps-pre: |
        - uses: example/pre@v1
          with:
            key: %{{ inputs.key }}
        - run: |
            - uses: example/script@v1
        - uses: example/dynamic@${{ inputs.ref }}
      steps-post: ${{ matrix.steps-post }}
    strategy:
      matrix:
        include:
          - steps-post: |
              - uses: example/post@v2
          - steps-post: |
              - uses: example/malformed@v3
                with: [
`
	const wrapper = `on:
  workflow_call:
    inputs:
      steps-pre: {type: string}
      steps-post: {type: string}
jobs:
  build:
    steps:
      - uses: envoyproxy/toolshed/actions/github/run@v1
        with:
          steps-pre: ${{ inputs.steps-pre }}
          steps-post: ${{ inputs.steps-post }}
`
	root := t.TempDir()
	for project, body := range map[string]string{
		"valid":      wrapper,
		"unrelated":  strings.Replace(wrapper, "envoyproxy/", "other/", 1),
		"undeclared": strings.ReplaceAll(wrapper, "type: string", "type: boolean"),
		"missing":    "",
	} {
		dir := filepath.Join(root, project, ".github", "workflows")
		mustWriteFile(t, filepath.Join(dir, "check.yml"), caller)
		if body != "" {
			mustWriteFile(t, filepath.Join(dir, "shared.yml"), body)
		}
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, project := range []string{"valid", "unrelated", "undeclared", "missing"} {
		src := sourceForPath(t, result, project+"/.github/workflows/check.yml")
		want := map[string]string{}
		if project == "valid" {
			want["example/pre@v1"] = "jobs.check.with.steps-pre"
			want["example/post@v2"] = "jobs.check.strategy.matrix.include[0].steps-post"
		}
		for _, dep := range src.Dependencies {
			if dep.OriginKind != OriginGit {
				continue
			}
			if want[dep.Raw] != dep.SourceGroup {
				t.Errorf("%s unexpected %+v", project, dep)
			}
			delete(want, dep.Raw)
		}
		if len(want) != 0 {
			t.Errorf("%s missing %v", project, want)
		}
	}
}

func TestLocalSetupRepositoryRoot(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, ".github", "workflows", "test.yml"), `jobs:
  test:
    steps:
      - uses: $/.github/actions/runtime
        with: {go-version: oldstable}
      - uses: $/.github/actions/runtime@main
        with: {go-version: 1.24}
      - uses: $/.github/actions/other/../runtime
        with: {go-version: 1.23}
      - uses: $/.github/actions/missing
        with: {go-version: 1.22}
`)
	mustWriteFile(t, filepath.Join(root, ".github", "actions", "runtime", "action.yml"), `inputs:
  go-version: {required: true}
runs:
  using: composite
  steps:
    - uses: actions/setup-go@v6
      with: {go-version: "${{ inputs.go-version }}"}
`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	src := sourceForPath(t, result, ".github/workflows/test.yml")
	var found []DependencyReference
	for _, dep := range src.Dependencies {
		if dep.Name == "go" {
			found = append(found, dep)
		}
	}
	if len(found) != 1 || found[0].VersionConstraint != "oldstable" || found[0].SourceGroup != "jobs.test.steps[0].with.go-version" {
		t.Fatalf("%+v", src)
	}
}
