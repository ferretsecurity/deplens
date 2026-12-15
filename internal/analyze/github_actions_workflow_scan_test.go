package analyze

import (
	"path/filepath"
	"testing"
)

func TestGithubActionsWorkflows(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "github-actions", "workflows"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	workflow := sourceForPath(t, result, ".github/workflows/package.yaml")
	if workflow.Detector != "github-actions-workflow" || workflow.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) {
		t.Fatalf("workflow = %+v", workflow)
	}
	want := map[string]string{
		"ghcr.io/acme/build:2@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef": "jobs.build.container.image",
		"postgres:16": "jobs.build.services.database.image",
		"node:22":     "jobs.test.container",
		"actions/checkout@11d5960a326750d5838078e36cf38b85af677262": "jobs.build.steps",
		"./.github/actions/local":                                   "jobs.build.steps",
		"acme/tools/setup@v2":                                       "jobs.build.steps",
		"docker://ghcr.io/acme/tool:1.0":                            "jobs.build.steps",
		"acme/shared/.github/workflows/release.yml@release/stable":  "jobs.release.uses",
	}
	for _, dep := range workflow.Dependencies {
		if group, ok := want[dep.Raw]; !ok || dep.SourceGroup != group {
			t.Fatalf("unexpected dependency %+v", dep)
		}
		delete(want, dep.Raw)
	}
	if len(want) > 0 {
		t.Fatalf("missing dependencies: %v", want)
	}
	local := sourceForPath(t, result, ".github/workflows/local.yml")
	if local.Detector != "github-actions-workflow" || local.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || !equalDependencies(local.Dependencies, []DependencyReference{
		{PackageType: "github", Raw: "./.github/workflows/check.yml", SourceGroup: "jobs.check.uses", OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_path": "./.github/workflows/check.yml"}},
	}) {
		t.Fatalf("local workflow = %+v", local)
	}
}

func TestGithubActionVersionComments(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "github-actions", "version-comments"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]map[string]int{
		"actions/checkout": {"v6.0.2": 1, "": 2},
		"owner/setup":      {"v5": 1}, "owner/check": {"v1.14": 1},
		"owner/prose": {"": 1}, "owner/main": {"": 1},
		"owner/repo/.github/workflows/ci.yml": {"2026.11.30.0": 1},
	}
	for _, dep := range sourceForPath(t, result, ".github/workflows/ci.yml").Dependencies {
		label := dep.Attributes["version_comment"]
		if dep.VersionConstraint != dep.Attributes["source_ref"] || dep.Raw != dep.Name+"@"+dep.VersionConstraint || want[dep.Name][label] == 0 || (dep.VersionConstraint == "v6" && label != "") {
			t.Fatalf("unexpected dependency: %+v", dep)
		}
		want[dep.Name][label]--
	}
	for name, labels := range want {
		for label, count := range labels {
			if count != 0 {
				t.Errorf("missing %s %q", name, label)
			}
		}
	}
}

func TestGithubActionsTemplates(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "github-actions", "templates"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	template := sourceForPath(t, result, "workflow-templates/ci.yml")
	nested := sourceForPath(t, result, ".github/workflows/examples/build/release.yaml")
	if template.Detector != "github-actions-template" || nested.Detector != "github-actions-nested" {
		t.Fatalf("unexpected detectors %s, %s", template.Detector, nested.Detector)
	}
	if dep := dependencyByName(t, template.Dependencies, "node"); dep.VersionConstraint != "22" {
		t.Errorf("%+v", dep)
	}
	if dep := dependencyByName(t, nested.Dependencies, "acme/shared/.github/workflows/release.yml"); dep.Attributes["source_url"] != "https://github.com/acme/shared" || dep.VersionConstraint != "v1" {
		t.Errorf("%+v", dep)
	}
}

func TestWorkflowExamplesAndModules(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "github-actions", "templates"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	example := sourceForPath(t, result, ".github/actions/demo/examples/build.yml")
	module := sourceForPath(t, result, "workflow-templates/shared.tpl.yaml")
	if example.Detector != "github-actions-example" || module.Detector != "github-actions-template" {
		t.Fatalf("unexpected detectors %s %s", example.Detector, module.Detector)
	}
	if dep := dependencyByName(t, example.Dependencies, "actions/checkout"); dep.SourceGroup != "jobs.test.steps" || dep.VersionConstraint != "v4" {
		t.Errorf("%+v", dep)
	}
	if dep := dependencyByName(t, module.Dependencies, "actions/checkout"); dep.SourceGroup != "prepare" || dep.VersionConstraint != "v3" {
		t.Errorf("%+v", dep)
	}
	if dep := dependencyByName(t, module.Dependencies, "go"); dep.SourceGroup != "prepare[1].with.go-version" || dep.VersionConstraint != "1.23" {
		t.Errorf("%+v", dep)
	}
}
