package analyze

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestScanMalformedLockPackages(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, tc := range []struct {
		path      string
		content   string
		want      []DependencyReference
		locations []string
	}{
		{
			path:    "mixed/composer.lock",
			content: `{"packages":[{"name":"a/b"},{"name":"a/b"},{}],"packages-dev":[{},{"name":"a/b"}]}`,
			want: []DependencyReference{
				{PackageType: "composer", Raw: "a/b", Name: "a/b", SourceGroup: "packages"},
				{PackageType: "composer", Raw: "a/b", Name: "a/b", SourceGroup: "packages-dev"},
			},
			locations: []string{"packages[2]", "packages-dev[0]"},
		},
		{
			path:      "invalid/composer.lock",
			content:   `{"packages-dev":[{"version":"1"}]}`,
			locations: []string{"packages-dev[0]"},
		},
		{
			path:      "mixed/renv.lock",
			content:   `{"R":{"Version":"4.4.0"},"Packages":{"ok":{"Version":"1"},"alias":{"Package":"ok","Version":"1"},"bad":{}}}`,
			want:      []DependencyReference{{PackageType: "cran", Raw: "ok@1", Name: "ok", Version: "1"}},
			locations: []string{`Packages["bad"]`},
		},
		{
			path:      "invalid/renv.lock",
			content:   `{"R":{"Version":"4.4.0"},"Packages":{"bad":{},"":{"Version":"1"}}}`,
			locations: []string{`Packages[""]`, `Packages["bad"]`},
		},
	} {
		t.Run(tc.path, func(t *testing.T) {
			dir := t.TempDir()
			mustWriteFile(t, filepath.Join(dir, tc.path), tc.content)
			result, err := Scan(dir, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			got := sourceForPath(t, result, tc.path)
			want := SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionUnsupported}
			if len(tc.want) > 0 {
				want.Extraction = ExtractionPartial
			}
			if got.Analysis != want {
				t.Errorf("analysis = %+v, want %+v", got.Analysis, want)
			}
			if !equalDependencies(got.Dependencies, tc.want) {
				t.Errorf("dependencies = %+v, want %+v", got.Dependencies, tc.want)
			}
			if len(got.Diagnostics) != len(tc.locations) {
				t.Fatalf("diagnostics = %+v, want warnings for %v", got.Diagnostics, tc.locations)
			}
			for i, location := range tc.locations {
				d := got.Diagnostics[i]
				if d.Severity != DiagnosticWarning || d.Code != "dependency-extraction-incomplete" || !strings.Contains(d.Message, location) {
					t.Errorf("diagnostic = %+v, want incomplete extraction warning for %s", d, location)
				}
			}
		})
	}
}
