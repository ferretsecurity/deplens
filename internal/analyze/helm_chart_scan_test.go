package analyze

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanHelmLegacyRequirements(t *testing.T) {
	ruleset := mustLoadDefaultRules(t)
	for _, fixture := range []string{"chart-v1-requirements", "chart-legacy-requirements"} {
		t.Run(fixture, func(t *testing.T) {
			result, err := Scan(filepath.Join("..", "..", "testdata", "helm", fixture), nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			if len(result.Sources) != 1 {
				t.Fatalf("sources = %+v, want only Chart.yaml", result.Sources)
			}
			source := sourceForPath(t, result, "Chart.yaml")
			if source.Detector != "helm-chart" || source.Analysis != (SourceAnalysis{PresencePresent, ExtractionComplete}) {
				t.Fatalf("source = %+v", source)
			}
			want := []DependencyReference{{PackageType: "generic", Raw: "redis@1.2.3", Name: "redis", VersionConstraint: "1.2.3", SourceGroup: "dependencies", OriginKind: OriginRegistry, Relationship: RelationshipDirect, Scope: ScopeRuntime, Attributes: map[string]string{"source_url": "https://example.com"}}}
			if !equalDependencies(source.Dependencies, want) {
				t.Fatalf("dependencies = %#v, want %#v", source.Dependencies, want)
			}
		})
	}
}

func TestScanHelmRequirementsOwnership(t *testing.T) {
	const metadata = "name: demo\nversion: 1.0.0\n"
	const requirements = "dependencies: [{name: redis, version: 1.2.3}]\n"
	const inline = "dependencies: [{name: inline, version: 2.0.0}]\n"
	tests := []struct {
		name         string
		chart        string
		requirements string
		wantChart    bool
		wantAnsible  bool
		wantName     string
	}{
		{"nested v1", "apiVersion: v1\n" + metadata, requirements, true, false, "redis"},
		{"v1 sibling overrides inline", "apiVersion: v1\n" + metadata + inline, requirements, true, false, "redis"},
		{"v2 inline stays inline", "apiVersion: v2\n" + metadata + inline, requirements, true, true, "inline"},
		{"v2 ignores malformed sibling", "apiVersion: v2\n" + metadata + inline, "dependencies: [\n", true, true, "inline"},
		{"v2 ignores legacy sibling", "apiVersion: v2\n" + metadata, requirements, true, true, ""},
		{"v1 without sibling", "apiVersion: v1\n" + metadata, "", true, false, ""},
		{"missing API without sibling", metadata, "", false, false, ""},
		{"missing API with only inline", metadata + inline, "", false, false, ""},
		{"missing chart name", "apiVersion: v1\nversion: 1.0.0\n", requirements, false, true, ""},
		{"missing chart version", "apiVersion: v1\nname: demo\n", requirements, false, true, ""},
		{"standalone requirements", "", requirements, false, true, ""},
		{"Ansible roles sibling", "apiVersion: v1\n" + metadata, "roles: [geerlingguy.redis]\n", true, true, ""},
		{"Ansible collections sibling", "apiVersion: v1\n" + metadata, "collections: [community.general]\n", true, true, ""},
		{"Ansible list sibling", "apiVersion: v1\n" + metadata, "- src: geerlingguy.redis\n", true, true, ""},
		{"missing API with Ansible sibling", metadata, "roles: [geerlingguy.redis]\n", false, true, ""},
		{"mixed Helm and Ansible sibling", "apiVersion: v1\n" + metadata, requirements + "roles: [geerlingguy.redis]\n", true, true, "redis"},
		{"empty legacy dependencies", "apiVersion: v1\n" + metadata, "dependencies: []\n", true, false, ""},
		{"missing API with empty legacy list", metadata, "dependencies: []\n", true, false, ""},
		{"null legacy dependencies", "apiVersion: v1\n" + metadata, "dependencies: null\n", true, true, ""},
	}
	ruleset := mustLoadDefaultRules(t)
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			root := t.TempDir()
			if test.chart != "" {
				mustWriteFile(t, filepath.Join(root, "nested", "Chart.yaml"), test.chart)
			}
			if test.requirements != "" {
				mustWriteFile(t, filepath.Join(root, "nested", "requirements.yaml"), test.requirements)
			}
			mustWriteFile(t, filepath.Join(root, "ansible", "requirements.yaml"), "roles: [geerlingguy.redis]\n")
			mustWriteFile(t, filepath.Join(root, "nested", "requirements.yml"), "collections: [community.general]\n")
			result, err := Scan(root, nil, ruleset)
			if err != nil {
				t.Fatal(err)
			}
			wantCount := 2
			if test.wantChart {
				wantCount++
				source := sourceForPath(t, result, "nested/Chart.yaml")
				presence := PresenceAbsent
				if test.wantName != "" {
					presence = PresencePresent
					if len(source.Dependencies) != 1 || source.Dependencies[0].Name != test.wantName {
						t.Fatalf("dependencies = %+v, want %s once", source.Dependencies, test.wantName)
					}
				} else if len(source.Dependencies) != 0 {
					t.Fatalf("unexpected dependencies: %+v", source.Dependencies)
				}
				if source.Analysis != (SourceAnalysis{presence, ExtractionComplete}) {
					t.Fatalf("analysis = %+v", source.Analysis)
				}
			}
			if test.wantAnsible {
				wantCount++
				if sourceForPath(t, result, "nested/requirements.yaml").Detector != "ansible-requirements" {
					t.Fatal("lost sibling Ansible source")
				}
			}
			if len(result.Sources) != wantCount {
				t.Fatalf("sources = %+v, want %d", result.Sources, wantCount)
			}
			if sourceForPath(t, result, "ansible/requirements.yaml").Detector != "ansible-requirements" {
				t.Fatal("lost unrelated Ansible source")
			}
			if sourceForPath(t, result, "nested/requirements.yml").Detector != "ansible-requirements" {
				t.Fatal("lost Ansible .yml sibling")
			}
		})
	}
}

func TestScanHelmRequirementsSymlinkInsideRoot(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "shared", "legacy.yaml"), "dependencies: [{name: redis, version: 1.2.3}]\n")
	mustWriteFile(t, filepath.Join(root, "nested", "Chart.yaml"), "apiVersion: v1\nname: demo\nversion: 1.0.0\n")
	if err := os.Symlink("../shared/legacy.yaml", filepath.Join(root, "nested", "requirements.yaml")); err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 1 || len(result.Sources[0].Dependencies) != 1 || result.Sources[0].Dependencies[0].Name != "redis" {
		t.Fatalf("sources = %+v, want redis once on the chart", result.Sources)
	}
}

func TestScanHelmRequirementsStayInsideRoot(t *testing.T) {
	root := t.TempDir()
	external := filepath.Join(t.TempDir(), "requirements.yaml")
	mustWriteFile(t, external, "dependencies: [{name: outside, version: 1.0.0}]\n")
	mustWriteFile(t, filepath.Join(root, "nested", "Chart.yaml"), "apiVersion: v1\nname: demo\nversion: 1.0.0\n")
	if err := os.Symlink(external, filepath.Join(root, "nested", "requirements.yaml")); err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "nested/Chart.yaml")
	if source.Analysis.Extraction != ExtractionFailed || len(source.Dependencies) != 0 || len(source.Diagnostics) == 0 {
		t.Fatalf("source = %+v, want a bounded sibling read failure", source)
	}
}
