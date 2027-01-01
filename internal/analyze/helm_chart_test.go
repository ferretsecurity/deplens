package analyze

import (
	"path/filepath"
	"testing"
)

func TestHelmChartFixturesExtractDependencyReferences(t *testing.T) {
	tests := []struct {
		name     string
		fixture  string
		analysis SourceAnalysis
		want     []DependencyReference
	}{
		{
			name:     "registry repository dependency",
			fixture:  "chart-registry-repository",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{
				{PackageType: "generic", Raw: "java@5.2.1", Name: "java", VersionConstraint: "5.2.1", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_url": "https://charts.example.test/repository"}},
			},
		},
		{
			name:     "local chart dependency",
			fixture:  "chart-local-repository",
			analysis: SourceAnalysis{Presence: PresencePresent, Extraction: ExtractionComplete},
			want: []DependencyReference{
				{PackageType: "generic", Raw: "kviklet@>=0.1.0", Name: "kviklet", VersionConstraint: ">=0.1.0", SourceGroup: "dependencies", OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_path": "../kviklet"}},
			},
		},
		{
			name:     "chart without dependencies",
			fixture:  "chart-empty",
			analysis: SourceAnalysis{Presence: PresenceAbsent, Extraction: ExtractionComplete},
			want:     []DependencyReference{},
		},
	}

	ruleset := mustLoadDefaultRules(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "helm", test.fixture), nil, ruleset)
			if err != nil {
				t.Fatalf("Scan: %v", err)
			}
			source := sourceForPath(t, result, "Chart.yaml")
			if source.Detector != "helm-chart" || source.Analysis != test.analysis {
				t.Fatalf("source = %+v", source)
			}
			if !equalDependencies(source.Dependencies, test.want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, test.want)
			}
		})
	}
}

func TestHelmChartLegacyRequirementsAnalysis(t *testing.T) {
	for _, test := range []struct {
		name         string
		requirements string
		wantError    bool
	}{
		{"malformed YAML", "dependencies: [\n", true},
		{"wrong dependency shape", "dependencies: {name: redis}\n", true},
		{"readable and incomplete entries", "dependencies: [{name: local, version: 1.0.0, repository: 'file://../local'}, {name: missing-version}]\n", false},
	} {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			mustWriteFile(t, filepath.Join(root, "requirements.yaml"), test.requirements)
			result, err := (helmChartParser{}).AnalyzeInRoot(scanRoot{path: root}, filepath.Join(root, "Chart.yaml"), []byte("apiVersion: v1\nname: demo\nversion: 1.0.0\n"))
			if test.wantError {
				if err == nil {
					t.Fatal("expected requirements parse failure")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if result.Analysis != (SourceAnalysis{PresencePresent, ExtractionPartial}) || len(result.Diagnostics) != 1 {
				t.Fatalf("result = %+v", result)
			}
			want := []DependencyReference{{Raw: "local@1.0.0", Name: "local", VersionConstraint: "1.0.0", SourceGroup: "dependencies", OriginKind: OriginPath, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_path": "../local"}}}
			if !equalDependencies(result.Dependencies, want) {
				t.Fatalf("dependencies = %#v, want %#v", result.Dependencies, want)
			}
		})
	}
}

func TestHelmRequirementsRecognition(t *testing.T) {
	const chart = "dependencies: [{name: app, version: 1, repository: https://charts.example.org}]"
	for input, want := range map[string]bool{
		chart:                            true,
		chart + "\nroles: []":            false,
		chart + "\n---\ncollections: []": false,
		"dependencies: [{name: app, version: 1}]":                       false,
		"dependencies: [{name: app, version: 1, repository: https://}]": false,
		"- src: example.role":                                           false,
		"dependencies: [":                                               false,
	} {
		result, err := (helmRequirementsParser{}).Analyze("requirements.yaml", []byte(input))
		if err != nil || result.Recognized != want {
			t.Errorf("%q got %+v, %v", input, result, err)
		}
	}
}
