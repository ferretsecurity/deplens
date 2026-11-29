package analyze

import (
	"path/filepath"
	"slices"
	"testing"
)

func TestScanJavaScriptWorkspaceOwnership(t *testing.T) {
	for _, test := range []struct {
		name     string
		patterns string
	}{
		{"exclusion first", "['!apps/excluded', 'apps/*']"},
		{"exclusion last", "['apps/*', '!apps/excluded']"},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			for path, content := range map[string]string{
				"package.json":               `{"packageManager":"pnpm@10.0.0"}`,
				"pnpm-workspace.yaml":        "packages: " + test.patterns + "\ncatalog: {widget: ^2.3.0}\n",
				"pnpm-lock.yaml":             "lockfileVersion: '9.0'\nimporters: {}\n",
				"apps/member/package.json":   `{"dependencies":{"widget":"catalog:"}}`,
				"apps/excluded/package.json": `{"packageManager":"pnpm@10.0.0","dependencies":{"widget":"catalog:"}}`,
			} {
				mustWriteFile(t, filepath.Join(root, path), content)
			}
			result, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}

			member := sourceForPath(t, result, "apps/member/package.json")
			if member.Analysis.Extraction != ExtractionComplete ||
				dependencyByName(t, member.Dependencies, "widget").VersionConstraint != "^2.3.0" ||
				!slices.Equal(member.Lockfiles, []string{"pnpm-lock.yaml"}) {
				t.Errorf("workspace member did not inherit its catalog and lockfile: %+v", member)
			}
			excluded := sourceForPath(t, result, "apps/excluded/package.json")
			if excluded.Analysis.Extraction != ExtractionPartial ||
				dependencyByName(t, excluded.Dependencies, "widget").VersionConstraint != "" ||
				excluded.Lockfiles == nil || len(excluded.Lockfiles) != 0 {
				t.Errorf("excluded project inherited workspace data: %+v", excluded)
			}
			const check CheckID = "javascript-pnpm-lockfile-missing"
			findings := findingsForCheck(result.Findings, check)
			if len(findings) != 1 || findings[0].Subject.ProjectRoot != "apps/excluded" ||
				!slices.Equal(findings[0].Locations, []FindingLocation{{Path: excluded.Path}}) {
				t.Errorf("expected one missing lockfile finding for the excluded project, got %+v", findings)
			}
		})
	}
}
