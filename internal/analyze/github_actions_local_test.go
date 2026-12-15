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
