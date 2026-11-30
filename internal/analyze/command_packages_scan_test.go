package analyze

import (
	"path/filepath"
	"testing"
)

func TestScanQuotedInstallCommands(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path, content, name, group string
		packageType                PackageType
	}{
		{"Dockerfile", "FROM scratch\nRUN n''pm install tool@1.2.3\n", "tool", "RUN", "npm"},
		{".gitlab-ci.yml", "build:\n  script:\n    - p''ip in''stall requests==1.2.3\n", "requests", "build.script[0]", "pypi"},
		{".gitlab-ci.yml", "build:\n  script: n''pm install tool@1.2.3\n", "tool", "build.script", "npm"},
		{".github/workflows/build.yml", "jobs:\n  build:\n    steps:\n      - run: n''px tool@1.2.3\n", "tool", "jobs.build.steps[0].run", "npm"},
		{".travis.yml", "install: core''pack prepare pnpm@1.2.3\n", "pnpm", "install", "npm"},
		{"Makefile", "tools:\n\tgo in''stall example.com/tool@v1.2.3\n", "example.com/tool", "recipe line 2", "golang"},
	} {
		t.Run(tc.path+"/"+tc.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, tc.path), tc.content)

			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			source := sourceForPath(t, result, tc.path)
			if source.Analysis.Extraction != ExtractionComplete || len(source.Dependencies) != 1 {
				t.Fatalf("expected complete extraction of one dependency, got %+v", source)
			}
			dep := source.Dependencies[0]
			if dep.Name != tc.name || dep.PackageType != tc.packageType || dep.SourceGroup != tc.group {
				t.Fatalf("unexpected dependency: %+v", dep)
			}
		})
	}
}
