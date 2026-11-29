package analyze

import (
	"path/filepath"
	"testing"
)

func TestGoToolInstallScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "go-tool-installs"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct{ path, pkg, version, group string }{
		{"workhorse/Makefile", "honnef.co/go/tools/cmd/staticcheck", "2026.1", "recipe line 2"},
		{"GNUmakefile", "golang.org/x/tools/cmd/stringer", "v0.30.0", "recipe line 2"},
		{"mk/tools.mk", "golang.org/x/vuln/cmd/govulncheck", "latest", "recipe line 2"},
		{".gitlab-ci.yml", "golang.org/x/vuln/cmd/govulncheck", "latest", "security.before_script[0]"},
		{".gitlab/ci/test.gitlab-ci.yml", "gitlab.com/gitlab-org/fleeting/fleeting-plugin-static/cmd/fleeting-plugin-static", "latest", "test.script[0]"},
	} {
		t.Run(tc.path, func(t *testing.T) {
			source := sourceForPath(t, result, tc.path)
			var tool, image bool
			for _, dep := range source.Dependencies {
				switch dep.PackageType {
				case "golang":
					tool = dep.Name == tc.pkg && dep.VersionConstraint == tc.version && dep.Raw == tc.pkg+"@"+tc.version &&
						dep.SourceGroup == tc.group && dep.Scope == ScopeBuild && dep.Relationship == RelationshipDirect
				case "docker":
					image = dep.Raw == "golang:1.26"
				}
			}
			if !tool || tc.path == ".gitlab-ci.yml" && !image || source.Analysis.Extraction != ExtractionComplete {
				t.Fatalf("source = %+v", source)
			}
		})
	}
}
