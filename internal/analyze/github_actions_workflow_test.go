package analyze

import (
	"fmt"
	"strings"
	"testing"
)

func TestGithubActionsWorkflowReferences(t *testing.T) {
	result, err := (githubActionsWorkflowParser{}).Analyze("ci.yaml", []byte(`
jobs:
  check:
    steps:
      - uses: acme/actions/setup@v2
      - uses: docker://ghcr.io/acme/tool:1.0
  release:
    uses: acme/ci/.github/workflows/release.yaml@release/stable
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{Raw: "acme/actions/setup@v2", Name: "acme/actions/setup", VersionConstraint: "v2", SourceGroup: "jobs.check.steps", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_ref": "v2", "source_url": "https://github.com/acme/actions", "source_path": "setup"}},
		{Raw: "docker://ghcr.io/acme/tool:1.0", PackageType: "docker", Name: "ghcr.io/acme/tool", Version: "1.0", SourceGroup: "jobs.check.steps", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{Raw: "acme/ci/.github/workflows/release.yaml@release/stable", Name: "acme/ci/.github/workflows/release.yaml", VersionConstraint: "release/stable", SourceGroup: "jobs.release.uses", OriginKind: OriginGit, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_url": "https://github.com/acme/ci", "source_ref": "release/stable", "source_path": ".github/workflows/release.yaml"}},
	}
	if !equalDependencies(result.Dependencies, want) {
		t.Fatalf("dependencies = %#v, want %#v", result.Dependencies, want)
	}
}

func TestGithubActionsWorkflowContainerImages(t *testing.T) {
	result, err := (githubActionsWorkflowParser{}).Analyze("ci.yaml", []byte(`
jobs:
  build:
    container: node:22
    services:
      database:
        image: postgres:16
        env:
          IMAGE: ignored:1
      cache:
        image: redis
  release:
    container:
      image: localhost:5000/acme/tool:2@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef
      credentials:
        username: ignored
        password: ignored
      env:
        IMAGE: ignored:2
    services:
      database:
        image: postgres:16
`))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{PackageType: "docker", Raw: "node:22", Name: "node", Version: "22", SourceGroup: "jobs.build.container", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{PackageType: "docker", Raw: "redis", Name: "redis", SourceGroup: "jobs.build.services.cache.image", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{PackageType: "docker", Raw: "postgres:16", Name: "postgres", Version: "16", SourceGroup: "jobs.build.services.database.image", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
		{PackageType: "docker", Raw: "localhost:5000/acme/tool:2@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef", Name: "localhost:5000/acme/tool", Version: "2", SourceGroup: "jobs.release.container.image", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"digest": "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"}},
		{PackageType: "docker", Raw: "postgres:16", Name: "postgres", Version: "16", SourceGroup: "jobs.release.services.database.image", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime},
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(result.Diagnostics) != 0 || !equalDependencies(result.Dependencies, want) {
		t.Fatalf("result = %+v, want dependencies %#v", result, want)
	}
}

func TestGithubActionsWorkflowInvalidImagesKeepOtherReferences(t *testing.T) {
	for _, declaration := range []string{
		"container: ${{ matrix.image }}",
		"container: docker://node:${{ matrix.version }}",
		"container: {image: 'node:${{ matrix.version }}'}",
		"container: [node:22]",
		"container: {image: [node:22]}",
		"container: {image: true}",
		"container: {options: --privileged}",
		"services: []",
		"services: {database: postgres:16}",
		"services: {database: {image: '${{ matrix.image }}'}}",
		"services: {database: {image: 123}}",
		"services: {database: {image: null}}",
		"services: {database: {env: {IMAGE: ignored:1}}}",
	} {
		t.Run(declaration, func(t *testing.T) {
			result, err := (githubActionsWorkflowParser{}).Analyze("ci.yaml", []byte("jobs:\n  build:\n    "+declaration+"\n    steps:\n      - uses: actions/checkout@v4\n"))
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionPartial}) || len(result.Dependencies) != 1 || result.Dependencies[0].Raw != "actions/checkout@v4" {
				t.Fatalf("result = %+v", result)
			}
			if len(result.Diagnostics) != 1 || result.Diagnostics[0].Severity != DiagnosticWarning || !strings.Contains(result.Diagnostics[0].Message, "jobs.build.") {
				t.Fatalf("diagnostics = %+v", result.Diagnostics)
			}
		})
	}
}

func TestGithubActionsWorkflowMalformedImageReferences(t *testing.T) {
	for _, image := range []string{
		"https://registry.example.com/acme/tool:1",
		"docker://",
		"docker://docker://node:22",
		"docker://team//tool:1",
		"docker://rust@sha256:abc123",
		"ghcr.io/acme/tool:",
		"acme//tool:1",
		"Acme/Tool:1",
		"tool:bad/tag",
		"tool@sha256:abc123",
		"tool@sha256:" + strings.Repeat("g", 64),
		"tool@sha256:" + strings.Repeat("a", 64) + "@sha256:" + strings.Repeat("b", 64),
		"tool\nbogus:1",
	} {
		t.Run(image, func(t *testing.T) {
			content := "jobs:\n  build:\n    container:\n      image: " + fmt.Sprintf("%q", image) + "\n    services:\n      cache:\n        image: redis:7\n"
			result, err := (githubActionsWorkflowParser{}).Analyze("ci.yaml", []byte(content))
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis.Extraction != ExtractionPartial || len(result.Dependencies) != 1 || result.Dependencies[0].Name != "redis" || len(result.Diagnostics) != 1 || !strings.Contains(result.Diagnostics[0].Message, "jobs.build.container.image") {
				t.Fatalf("result = %+v", result)
			}
		})
	}
}

func TestGithubActionsWorkflowOnlyDynamicImages(t *testing.T) {
	result, err := (githubActionsWorkflowParser{}).Analyze("ci.yaml", []byte(`
jobs:
  build:
    container: ${{ matrix.image }}
    services:
      database:
        image: postgres:${{ inputs.version }}
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported}) || len(result.Dependencies) != 0 || len(result.Diagnostics) != 2 {
		t.Fatalf("result = %+v", result)
	}
	for _, diagnostic := range result.Diagnostics {
		if diagnostic.Severity != DiagnosticWarning || !strings.Contains(diagnostic.Message, "unresolved interpolation") {
			t.Fatalf("diagnostic = %+v", diagnostic)
		}
	}
}

func TestWorkflowTemplateRequiresTriggerAndJob(t *testing.T) {
	parser := githubActionsWorkflowParser{template: true}
	for _, input := range []string{
		"jobs: {build: {uses: acme/shared@v1}}",
		"on: push\njobs: {}",
		"on: push\njobs: {build: {steps: []}}",
		"on: push\njobs: {build: {uses: ' '}}",
		"name: example",
	} {
		result, err := parser.Analyze("ci.yaml", []byte(input))
		if err != nil || result.Recognized {
			t.Errorf("%q: got %+v, %v", input, result, err)
		}
	}
}

func TestGitHubActionPinAnnotations(t *testing.T) {
	const sha = "de0fac2e4500dabe0009e67214ff5f5447ce83dd"
	for _, tc := range []struct{ comment, want string }{
		{"ratchet:owner/actions/test@v1.2.3", "v1.2.3"},
		{"tag=v3", "v3"},
		{"@2.10.0", "2.10.0"},
		{"pin @v2.0.0-beta.1", "v2.0.0-beta.1"},
		{"ratchet:other/actions/test@v1", ""},
		{"ratchet:owner/actions@v1", ""},
		{"tag=v3 # extra", ""},
		{"@main", ""},
		{"pin @@v2", ""},
		{"tag=@v2", ""},
		{"pin v3.1.0", "v3.1.0"},
		{"v4.3.2 (sha-pinned)", "v4.3.2"},
		{"v2, pinned 2026-08-09", "v2"},
		{"v6.2.1; see release notes", "v6.2.1"},
		{"v5 # note", "v5"},
		{"v7.1.0 pinned to commit hash", "v7.1.0"},
		{"v2 https://github.com/owner/actions/commit/abc", "v2"},
		{"renovate: tag=v1.1", "v1.1"},
		{"1.2.3, matching workspace CI", "1.2.3"},
		{"v2 2026-05-26", "v2"},
		{"v3 latest", "v3"},
		{"v3 latest (consider upgrading to v4)", "v3"},
		{"v1.1.4 latest version, repo archived", "v1.1.4"},
		{"v1.1.4 Deprecated/EOL - needs replacement", "v1.1.4"},
		{"v1.2.3 TODO(owner) deprecated", "v1.2.3"},
		{"v1.5.3 - @user fork", "v1.5.3"},
		{"v1 zizmor: ignore[ref-version-mismatch]", "v1"},
		{"v3 , pinned to commit", "v3"},
		{"v2.1 @ SDK 1.4.3", "v2.1"},
		{"v4 Retry to avoid transient network errors", "v4"},
		{"v1 @ v2", ""},
		{"v2 @ SDK latest", ""},
		{"v1 Retry to v3", ""},
		{"v1.x , pin", ""},
		{"v1 latest v2", ""},
		{"v1 - v2", ""},
		{"v1+ unreleased", ""},
		{"renovate: tag=main", ""},
		{"v2.x (sha-pinned)", ""},
		{"v2_node20 # note", ""},
		{"v2.1.0 + unreleased changes", ""},
		{"2026-03-15 pin", ""},
		{"v2.0.1 v1", ""},
		{"pin v2 extra", ""},
		{"upgrade to v2", ""},
	} {
		raw := "owner/actions/test@" + sha
		input := "jobs:\n  test:\n    steps:\n      - uses: '" + raw + "' # " + tc.comment + "\n"
		got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(input))
		if err != nil || len(got.Dependencies) != 1 {
			t.Fatalf("%+v %v", got, err)
		}
		dep := got.Dependencies[0]
		if dep.Attributes["version_comment"] != tc.want || dep.Attributes["source_ref"] != sha || dep.VersionConstraint != sha || dep.Raw != raw || dep.Version != "" {
			t.Errorf("%q: %+v", tc.comment, dep)
		}
	}
}

func TestWorkflowModuleRecognition(t *testing.T) {
	parser := githubActionsWorkflowParser{template: true}
	for _, input := range []string{
		"steps: [{uses: actions/checkout@v4}]",
		"_module: false\nsteps: [{uses: actions/checkout@v4}]",
		"_module: 'true'\nsteps: [{uses: actions/checkout@v4}]",
		"_module: true\nmetadata: [a, b]",
		"_module: true\nsteps: []",
	} {
		got, err := parser.Analyze("shared.yml", []byte(input))
		if err != nil || got.Recognized {
			t.Errorf("%q: %+v %v", input, got, err)
		}
	}
}

func TestWorkflowDuplicateStepEnv(t *testing.T) {
	const workflow = `
jobs:
  test:
    steps:
      - uses: actions/setup-python@v5
        with: {python-version: 3.10}
        env: {A: first}
        env: {B: second}
`
	parser := githubActionsWorkflowParser{}
	got, err := parser.Analyze("ci.yml", []byte(workflow))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || !strings.Contains(got.Diagnostics[0].Message, "duplicate step env") || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if dep := dependencyByName(t, got.Dependencies, "python"); dep.VersionConstraint != "3.10" {
		t.Errorf("%+v", dep)
	}
	if _, err := parser.Analyze("ci.yml", []byte(workflow+"        uses: other/action@v2\n")); err == nil {
		t.Error("conflicting action declarations must fail")
	}
}

func TestWorkflowDockerScheme(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	got, err := (githubActionsWorkflowParser{}).Analyze("ci.yml", []byte(`
jobs:
  test:
    container: docker://rust:1.90.0
  build:
    container:
      image: docker://localhost:5000/org/tool:v2
    services:
      db:
        image: docker://postgres:16@`+digest))
	if err != nil || got.Analysis.Extraction != ExtractionComplete || len(got.Dependencies) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, tc := range []struct{ name, version, group string }{
		{"rust", "1.90.0", "jobs.test.container"},
		{"localhost:5000/org/tool", "v2", "jobs.build.container.image"},
		{"postgres", "16", "jobs.build.services.db.image"},
	} {
		dep := dependencyByName(t, got.Dependencies, tc.name)
		raw := "docker://" + tc.name + ":" + tc.version
		if tc.name == "postgres" {
			raw += "@" + digest
			if dep.Attributes["digest"] != digest {
				t.Errorf("%+v", dep)
			}
		}
		if dep.Raw != raw || dep.Version != tc.version || dep.SourceGroup != tc.group || dep.OriginKind != OriginRegistry || dep.Scope != ScopeRuntime || dep.PackageType != "docker" {
			t.Errorf("%+v", dep)
		}
	}
}

func TestCookiecutterWorkflow(t *testing.T) {
	const workflow = `
jobs:
  test:
    steps:
{%- if cookiecutter.run_tests %}
      - uses: actions/checkout@v4
        with:
          token: {% raw %}${{ secrets.TOKEN }}{% endraw %}
{%- else %}
      - uses: 'vendor/fallback@v1'
{%- endif %}
      - run: |
          uses: fake/script@v1
      # - uses: fake/comment@v1
      - uses: 'vendor/tool@{{ cookiecutter.version }}'
      - uses: 'vendor/{% raw %}tool{% endraw %}@v1'
`
	p := githubActionsWorkflowParser{}
	got, err := p.Analyze("ci.yaml", []byte(workflow))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	for _, d := range got.Dependencies {
		if d.Raw != "actions/checkout@v4" && d.Raw != "vendor/fallback@v1" {
			t.Errorf("unexpected action %+v", d)
		}
	}
	for _, invalid := range []string{strings.ReplaceAll(workflow, "cookiecutter.", "other."), workflow + "bad: ["} {
		if _, err := p.Analyze("ci.yaml", []byte(invalid)); err == nil {
			t.Error("expected parse error")
		}
	}
}

func TestWorkflowTemplateStepActions(t *testing.T) {
	const workflow = `jobs:
  build:
    steps:
      - uses: actions/checkout@v4
      - run: |
          uses: example/script@v1
`
	const qute = workflow + `      {#if build.gradle}
      - run: {tool.cli} {tool.cmd}
      - uses: example/{tool.name}@v1
      {#else}
      - uses: example/action@{ref}
      {/if}
`
	const secret = workflow + `      - uses: {{ secrets.ACTION }}
        with:
          token: {{ secrets.token }}
`
	const raw = "{{{{raw}}}}\n" + workflow + "{{{{/raw}}}}\n"
	parser := githubActionsWorkflowParser{}
	for _, tc := range []struct{ path, body string }{
		{"ci.yml", raw}, {"ci.tpl.qute.yml", qute}, {"ci.tpl.qute.yaml", qute}, {"ci.yml", secret},
	} {
		got, err := parser.Analyze(tc.path, []byte(tc.body))
		if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 1 || got.Dependencies[0].Raw != "actions/checkout@v4" {
			t.Errorf("%s: %+v %v", tc.path, got, err)
		}
	}
	for _, bad := range []string{qute, "{{{{raw}}}}\n" + workflow, raw + raw, secret + "bad: [", workflow + "      - uses: {{ other.placeholder }}\n"} {
		if _, err := parser.Analyze("ci.yml", []byte(bad)); err == nil {
			t.Errorf("expected parse error for %q", bad)
		}
	}
}

func TestWorkflowRecoverLiteralSteps(t *testing.T) {
	const workflow = `jobs:
  build:
    steps:
      - uses: actions/setup-node@v4
        with:
          node-version: 22
          message: "broken "quote""
          uses: example/input@v1
      - run: |
          with:
            uses: example/script@v1
      - uses: example/checkout@v2
`
	p := githubActionsWorkflowParser{}
	for _, body := range []string{workflow, "on:\n  workflow_dispatch\n  push:\n    branches: [main]\n" + strings.Replace(workflow, `"broken "quote""`, "ok", 1)} {
		got, err := p.Analyze("ci.yml", []byte(body))
		if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 2 {
			t.Fatalf("%+v %v", got, err)
		}
		for _, d := range got.Dependencies {
			if d.Raw != "actions/setup-node@v4" && d.Raw != "example/checkout@v2" {
				t.Errorf("%+v", d)
			}
		}
	}
	for _, bad := range []string{workflow + "  broken: [", workflow + "        uses: duplicate/action@v3\n", "on:\n  bad: [\njobs: {}\n"} {
		if _, err := p.Analyze("ci.yml", []byte(bad)); err == nil {
			t.Errorf("expected parse error for %q", bad)
		}
	}
}

func TestWorkflowAdditionalDocuments(t *testing.T) {
	const first = `jobs:
  ci:
    steps:
      - uses: actions/checkout@v4
      - run: |
          ---
          uses: fake/script@v1
`
	const more = `--- # another workflow
jobs:
  build:
    steps:
      - uses: example/build@v2
      - uses: ${{ inputs.action }}
---
jobs:
  check:
    steps:
      - uses: example/check@v3
`
	p := githubActionsWorkflowParser{}
	for _, tc := range []struct {
		suffix          string
		count, warnings int
	}{
		{"", 1, 0}, {more, 3, 2}, {"---\njobs: [", 1, 1}, {"---\nuses: fake/top@v2\n", 1, 1},
	} {
		got, err := p.Analyze("ci.yml", []byte(first+tc.suffix))
		if err != nil || len(got.Diagnostics) != tc.warnings || len(got.Dependencies) != tc.count || (tc.warnings > 0 && got.Analysis.Extraction != ExtractionPartial) {
			t.Fatalf("%+v %v", got, err)
		}
		for _, dep := range got.Dependencies {
			if dep.Raw != "actions/checkout@v4" && dep.Raw != "example/build@v2" && dep.Raw != "example/check@v3" {
				t.Errorf("%+v", dep)
			}
		}
	}
}

func TestWorkflowMisindentedShellStep(t *testing.T) {
	const workflow = `jobs:
  build:
    steps:
      - uses: actions/checkout@v4
      - name: cleanup
          working-directory: ./build
          run: |
            - uses: fake/script@v1
      - uses: example/publish@v2
`
	p := githubActionsWorkflowParser{}
	got, err := p.Analyze("ci.yml", []byte(workflow))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || len(got.Dependencies) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	for _, dep := range got.Dependencies {
		if dep.Raw != "actions/checkout@v4" && dep.Raw != "example/publish@v2" {
			t.Errorf("%+v", dep)
		}
	}
	if _, err := p.Analyze("ci.yml", []byte(strings.Replace(workflow, "working-directory: ./build", "uses: ambiguous/action@v3", 1))); err == nil {
		t.Fatal("unexpected recovery of a malformed action step")
	}
}

func TestForgeActionEnvironmentRevision(t *testing.T) {
	p := githubActionsWorkflowParser{forge: true}
	const raw = "actions/checkout@${{ env.PIN }}"
	dep, ok := p.repositoryDependency(raw, "jobs.ci.steps")
	if !ok || dep.Raw != raw || dep.Name != "actions/checkout" || dep.VersionConstraint != "" || dep.Version != "" || len(dep.Attributes) != 0 {
		t.Fatalf("%+v", dep)
	}
	for _, bad := range []string{"${{ env.OWNER }}/checkout@v1", "actions/checkout@v${{ env.PIN }}", "actions/checkout@${{ env.PIN || 'v4' }}", "actions/checkout@${{ env. }}", "actions/checkout@v 4"} {
		if _, ok := p.repositoryDependency(bad, "jobs.ci.steps"); ok {
			t.Errorf("accepted %q", bad)
		}
	}
}
