package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestDefaultRulesScanPackageLockLinks(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	fixture, err := os.ReadFile(filepath.Join("..", "..", "testdata", "javascript", "package-lock-v3-links", "package-lock.json"))
	if err != nil {
		t.Fatal(err)
	}
	want := []DependencyReference{
		{PackageType: "npm", Raw: "@local/scoped-alias@2.0.0", Name: "@acme/scoped", Version: "2.0.0", SourceGroup: "devDependencies", Attributes: map[string]string{"declared_name": "@local/scoped-alias"}},
		{PackageType: "npm", Raw: "@theia/core@1.77.0", Name: "@theia/core", Version: "1.77.0", SourceGroup: "dependencies"},
		{PackageType: "npm", Raw: "alias@1.77.0", Name: "@theia/core", Version: "1.77.0", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "alias"}},
		{PackageType: "npm", Raw: "empty-resolved", Name: "empty-resolved"},
		{PackageType: "npm", Raw: "missing", Name: "missing", SourceGroup: "dependencies"},
		{PackageType: "npm", Raw: "nameless@5.0.0", Name: "nameless", Version: "5.0.0", SourceGroup: "dependencies"},
		{PackageType: "npm", Raw: "optional@6.0.0", Name: "optional", Version: "6.0.0", SourceGroup: "optionalDependencies"},
		{PackageType: "npm", Raw: "parent@1.0.0", Name: "parent", Version: "1.0.0"},
		{PackageType: "npm", Raw: "nested@4.0.0", Name: "@acme/nested", Version: "4.0.0", Attributes: map[string]string{"declared_name": "nested"}},
		{PackageType: "npm", Raw: "regular@3.0.0", Name: "regular", Version: "3.0.0"},
		{PackageType: "npm", Raw: "versionless", Name: "@acme/versionless", SourceGroup: "dependencies", Attributes: map[string]string{"declared_name": "versionless"}},
		{PackageType: "npm", Raw: "uninstalled@8.0.0", Name: "uninstalled", Version: "8.0.0"},
	}

	for _, version := range []int{2, 3} {
		for _, tc := range []struct {
			filename string
			detector DetectorID
		}{
			{filename: "package-lock.json", detector: "js-npm-lock"},
			{filename: "npm-shrinkwrap.json", detector: "js-npm-shrinkwrap"},
		} {
			t.Run(fmt.Sprintf("v%d/%s", version, tc.filename), func(t *testing.T) {
				root := t.TempDir()
				content := strings.Replace(string(fixture), `"lockfileVersion": 3`, fmt.Sprintf(`"lockfileVersion": %d`, version), 1)
				mustWriteFile(t, filepath.Join(root, tc.filename), content)

				result, err := Scan(root, nil, ruleset)
				if err != nil {
					t.Fatal(err)
				}
				if len(result.Sources) != 1 {
					t.Fatalf("expected one source, got %+v", result.Sources)
				}
				source := result.Sources[0]
				if source.Path != tc.filename || source.Detector != tc.detector ||
					source.Analysis != (SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete}) || len(source.Diagnostics) != 0 {
					t.Fatalf("unexpected source: %+v", source)
				}
				if !reflect.DeepEqual(source.Dependencies, want) {
					t.Fatalf("dependencies mismatch:\n got: %+v\nwant: %+v", source.Dependencies, want)
				}
			})
		}
	}
}
