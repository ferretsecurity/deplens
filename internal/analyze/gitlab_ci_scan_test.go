package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestGitlabCIScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "gitlab-ci"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path       string
		detector   DetectorID
		extraction ExtractionState
		want       map[string]string
	}{
		{".gitlab-ci.yml", "gitlab-ci", ExtractionComplete, map[string]string{"build.image": "alpine:3.22", "default.image.name": "ruby:3.4", "default.services[0]": "redis:7", "default.services[1].name": "postgres:19.0"}},
		{".gitlab/doxygen.yml", "gitlab-ci-fragment", ExtractionComplete, map[string]string{"build_doxygen_docker.image": "docker:24.0.5-cli", "build_doxygen_docker.services[0]": "docker:24.0.5-dind"}},
		{".gitlab/ci/jobs.gitlab-ci.yml", "gitlab-ci", ExtractionPartial, map[string]string{".with-postgres.services[0].name": "postgres:19.0"}},
		{"build/build.gitlab-ci.yml", "gitlab-ci", ExtractionComplete, map[string]string{"image": "docker:dind", "services[0]": "docker:dind"}},
	}
	for _, tt := range cases {
		t.Run(tt.path, func(t *testing.T) {
			source := sourceForPath(t, result, tt.path)
			if source.Detector != tt.detector || source.Analysis.Presence != PresencePresent || source.Analysis.Extraction != tt.extraction {
				t.Fatalf("source = %+v", source)
			}
			if len(source.Dependencies) != len(tt.want) {
				t.Fatalf("dependencies = %+v", source.Dependencies)
			}
			for _, dep := range source.Dependencies {
				if tt.want[dep.SourceGroup] != dep.Raw || dep.PackageType != "docker" || dep.Relationship != RelationshipDirect || dep.Scope != ScopeRuntime {
					t.Fatalf("dependency = %+v", dep)
				}
			}
		})
	}
}

func TestGitlabCIPackageInstallScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "gitlab-ci"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "build/gitlab-ci-packages.yml")
	want := map[string]string{
		"uv":               "before_script",
		"yamllint":         "default.after_script",
		"check-jsonschema": "verify.script[0][0]",
		"requests":         "verify.script[1]",
	}
	if source.Detector != "gitlab-ci" || len(source.Dependencies) != len(want) {
		t.Fatalf("source = %+v", source)
	}
	for _, dep := range source.Dependencies {
		if dep.SourceGroup != want[dep.Name] || dep.PackageType != "pypi" || dep.Relationship != RelationshipDirect || dep.Scope != ScopeBuild {
			t.Fatalf("dependency = %+v", dep)
		}
		delete(want, dep.Name)
	}
}

func TestGitlabCIMixedInstallCommands(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, ".gitlab-ci.yml"), `build:
  script:
    - - npm install eslint@9 && pip install requests==2.32.4 && go install example.com/tool@v1.2.3 && apk add curl
    - pip install broken &&
    - npm install broken &&
`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, ".gitlab-ci.yml")
	if source.Analysis.Extraction != ExtractionPartial || len(source.Diagnostics) != 1 {
		t.Fatalf("source = %+v", source)
	}
	diagnostic := source.Diagnostics[0]
	if diagnostic.Code != incompleteExtractionCode || !strings.HasPrefix(diagnostic.Message, "build.script[2]: npm command shell could not be parsed") {
		t.Fatalf("diagnostic = %+v", diagnostic)
	}

	want := map[string]PackageType{"eslint": "npm", "requests": "pypi", "example.com/tool": "golang"}
	if len(source.Dependencies) != len(want) {
		t.Fatalf("dependencies = %+v", source.Dependencies)
	}
	for _, dep := range source.Dependencies {
		if dep.PackageType != want[dep.Name] || dep.SourceGroup != "build.script[0][0]" {
			t.Fatalf("dependency = %+v", dep)
		}
		delete(want, dep.Name)
	}
}

func TestGitlabCIComponentScan(t *testing.T) {
	result, err := Scan("../../testdata/gitlab-ci", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "component.gitlab-ci.yml")
	d := dependencyByName(t, s.Dependencies, "team/ci")
	if d.Raw != "$CI_SERVER_FQDN/team/ci/build@1.2.3" || d.PackageType != "generic" || d.OriginKind != OriginGit || d.SourceGroup != "include.component" || d.Version != "" || d.VersionConstraint != "1.2.3" || d.Scope != ScopeBuild || d.Relationship != RelationshipDirect {
		t.Fatal(d)
	}
}

func TestGitlabComponentFallback(t *testing.T) {
	rules := mustLoadDefaultRules(t)
	result, err := Scan("../../testdata/gitlab-ci", nil, rules)
	if err != nil {
		t.Fatal(err)
	}
	for _, dir := range []string{"ci", "gitlab-ci-config"} {
		s := sourceForPath(t, result, dir+"/component.yml")
		if len(s.Dependencies) != 1 || s.Dependencies[0].Name != "team/project" {
			t.Fatal(s)
		}
	}
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "ci", "other.yml"), "image: alpine:3\ncomponent: local")
	mustWriteFile(t, filepath.Join(root, "gitlab-ci-config", "broken.yml"), "component: [")
	result, err = Scan(root, nil, rules)
	if err != nil || len(result.Sources) != 0 {
		t.Fatal(result, err)
	}
}

func TestScanCIFragments(t *testing.T) {
	result, err := Scan("../../testdata/ci-fragments", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		path             string
		detector         DetectorID
		name, group, ref string
	}{
		{".circleci/continue/build.yml", "circleci", "circleci/node", "orbs.node", "5.2.0"},
		{".gitlab-ci/jobs/build.yml", "gitlab-ci-hidden-directory", "alpine", "build.image", ""},
		{".gitlab-ci.d/test.yaml", "gitlab-ci-parts", "redis", "test.services[0]", ""},
		{"gitlab-ci/deploy.yml", "gitlab-ci-directory", "team/ci", "include.project", "release/1"},
		{".gitlab-extra-ci.yml", "gitlab-ci", "team/ci", "include.project", ""},
	} {
		s := sourceForPath(t, result, tc.path)
		d := dependencyByName(t, s.Dependencies, tc.name)
		if s.Detector != tc.detector || d.SourceGroup != tc.group || d.VersionConstraint != tc.ref || s.Analysis.Extraction != ExtractionComplete {
			t.Fatalf("%s: %+v", tc.path, s)
		}
	}
}
