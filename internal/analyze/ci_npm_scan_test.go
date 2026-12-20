package analyze

import (
	"path/filepath"
	"testing"
)

func TestCINPMScan(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "ci-npm"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	cases := []struct {
		path  string
		state ExtractionState
		want  map[string]string
	}{
		{".gitlab-ci.yml", ExtractionPartial, map[string]string{"pnpm": "default.before_script[0]", "eslint": "lint-js.script[0]"}},
		{".travis.yml", ExtractionComplete, map[string]string{"coveralls": "after_success[0]", "@scope/check": "jobs.include[0].script"}},
		{".github/workflows/ci.yml", ExtractionComplete, map[string]string{"newman": "jobs.check.steps[1].run", "netlify-cli": "jobs.check.steps[2].run", "xo": "jobs.check.steps[2].run"}},
	}
	for _, tt := range cases {
		t.Run(tt.path, func(t *testing.T) {
			source := sourceForPath(t, result, tt.path)
			if source.Analysis.Extraction != tt.state {
				t.Fatalf("source=%+v", source)
			}
			got := map[string]string{}
			for _, dep := range source.Dependencies {
				if dep.PackageType == "npm" {
					got[dep.Name] = dep.SourceGroup
				}
			}
			if len(got) != len(tt.want) {
				t.Fatalf("got %v want %v", got, tt.want)
			}
			for name, group := range tt.want {
				if got[name] != group {
					t.Fatalf("got %v want %v", got, tt.want)
				}
			}
		})
	}
}

func TestScanTravisNodeVersion(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "ci-npm"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, ".travis.yml")
	for _, d := range source.Dependencies {
		if d.Name == "node" && d.PackageType == "generic" && d.VersionConstraint == "stable" && d.SourceGroup == "node_js" {
			return
		}
	}
	t.Fatalf("missing Travis Node selector: %+v", source)
}
