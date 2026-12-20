package analyze

import (
	"strings"
	"testing"
)

func TestGitlabCI(t *testing.T) {
	cases := []struct {
		name, content      string
		count, diagnostics int
		extraction         ExtractionState
	}{
		{"component header", "spec: {inputs: {}}\n---\ntest: {image: alpine:3}\n", 1, 0, ExtractionComplete},
		{"empty", "stages: [test]\n", 0, 0, ExtractionComplete},
		{"reserved keys", "variables: {image: alpine:3, services: [redis:7]}\nworkflow: {image: ignored:1}\n", 0, 0, ExtractionComplete},
		{"job mapping and digest", "test:\n  image: {name: 'registry.example:5000/team/tool:1@sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef'}\n  services: [{name: 'redis:7', alias: cache}]\n", 2, 0, ExtractionComplete},
		{"anchors", ".base: &base\n  image: alpine:3\ntest:\n  <<: *base\n", 2, 0, ExtractionComplete},
		{"repeated template anchors", ".base: &one {script: pip install discarded}\n.base: &two {script: pip install last}\ntest: {<<: *one}\n", 2, 0, ExtractionComplete},
		{"dynamic", "image: $IMAGE\nservices: [\"docker:${VERSION}-dind\"]\n", 0, 2, ExtractionUnsupported},
		{"reference tag", "test:\n  image: !reference [.base, image]\n", 0, 1, ExtractionUnsupported},
		{"partial", "image: alpine:3\nservices: [{alias: db}, 123, 'bad image', 'UPPER:tag']\n", 1, 4, ExtractionPartial},
		{"bad service list", "services: {name: postgres:19}\n", 0, 1, ExtractionUnsupported},
		{"null overrides", "image: null\nservices: null\ntest: {image: null, services: []}\n", 0, 0, ExtractionComplete},
	}
	for _, tt := range cases {
		t.Run(tt.name, func(t *testing.T) {
			result, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte(tt.content))
			if err != nil {
				t.Fatal(err)
			}
			if tt.name == "empty" || tt.name == "reserved keys" {
				if result.Recognized {
					t.Fatalf("unexpected recognition: %+v", result)
				}
				return
			}
			if !result.Recognized || result.Analysis.Extraction != tt.extraction || len(result.Dependencies) != tt.count || len(result.Diagnostics) != tt.diagnostics {
				t.Fatalf("result = %+v", result)
			}
			for _, dep := range result.Dependencies {
				if strings.Contains(dep.Raw, "@sha256:") && (dep.Name != "registry.example:5000/team/tool" || dep.Version != "1" || dep.Attributes["digest"] != "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef") {
					t.Fatalf("digest = %+v", dep)
				}
			}
		})
	}
}

func TestGitlabCIMalformed(t *testing.T) {
	if _, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte("job: [")); err == nil {
		t.Fatal("expected syntax error")
	}
}

func TestGitlabComponentIncludes(t *testing.T) {
	got, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte(`include:
  - component: gitlab.example:8443/group/sub/project/lint@feature/test
  - component: ${CI_SERVER_FQDN}/org/publish/release@~latest
  - local: /other.yml
  - component: gitlab.com/group/name/task@$VAR
job:
  include: {component: gitlab.com/org/nested/job@v1}
`))
	if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 {
		t.Fatal(got, err)
	}
	d := dependencyByName(t, got.Dependencies, "group/sub/project")
	if d.Attributes["host"] != "gitlab.example:8443" || d.Attributes["component"] != "lint" || d.VersionConstraint != "feature/test" || d.Attributes["source_ref"] != d.VersionConstraint {
		t.Fatal(d)
	}
	local := dependencyByName(t, got.Dependencies, "org/publish")
	if local.Attributes["host"] != "" || local.VersionConstraint != "~latest" {
		t.Fatal(local)
	}
}

func TestGitlabComponentSurvivesInvalidJob(t *testing.T) {
	got, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte("include: {component: gitlab.example/org/project/task@v1}\njob: {image: a, image: b}"))
	if err != nil || len(got.Dependencies) != 1 || got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) != 1 || !strings.Contains(got.Diagnostics[0].Message, "mapping key") {
		t.Fatal(got, err)
	}
	if _, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte("job: {image: a, image: b}")); err == nil {
		t.Fatal("expected invalid job error")
	}
}

func TestGitlabProjectIncludes(t *testing.T) {
	result, err := (gitlabCIParser{}).Analyze(".gitlab-ci.yml", []byte(`include:
  - project: team/sub/ci
    file: /test.yml
    ref: v1.2.0
  - project: team/other
    file: /build.yml
    ref: $BRANCH
  - project: $GROUP/lib
    file: /lint.yml
  - project: team/missing
  - project: team/empty
    file: []
  - project: team/bad
    file: [false]
  - local: /other.yml
`))
	if err != nil || len(result.Dependencies) != 2 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	pinned := dependencyByName(t, result.Dependencies, "team/sub/ci")
	if pinned.Attributes["source_ref"] != "v1.2.0" || pinned.OriginKind != OriginGit || pinned.VersionConstraint != "v1.2.0" {
		t.Fatal(pinned)
	}
	if d := dependencyByName(t, result.Dependencies, "team/other"); d.VersionConstraint != "" || d.Attributes["source_ref"] != "" {
		t.Fatal(d)
	}
}
