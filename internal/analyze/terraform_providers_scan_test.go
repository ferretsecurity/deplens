package analyze

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestTerraformSurveyProviderCoverage(t *testing.T) {
	root := filepath.Join("..", "..", "testdata", "terraform", "providers")
	expected, err := os.ReadFile(filepath.Join(root, "expected.txt"))
	if err != nil {
		t.Fatal(err)
	}
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	source := sourceForPath(t, result, "main.tf")
	if source.Detector != "terraform-providers" || source.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", source)
	}
	var names []string
	for _, dep := range source.Dependencies {
		names = append(names, dep.Name)
	}
	slices.Sort(names)
	if want := strings.Fields(string(expected)); !slices.Equal(names, want) {
		t.Fatalf("providers = %v, want %v", names, want)
	}
}

func TestTerraformProviderNamesAreModuleLocal(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "versions.tf"), `
terraform {
  required_providers {
    vcs = { source = "integrations/github" }
  }
}
`)
	mustWriteFile(t, filepath.Join(root, "main.tf"), `
provider "vcs" { alias = "work" }
resource "github_repository" "example" { provider = vcs.work }
`)
	mustWriteFile(t, filepath.Join(root, "child", "main.tofu"), `
data "vcs_project" "project" {}
resource "terraform_data" "first" {}
resource "terraform_data" "second" {}
`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	if len(result.Sources) != 2 {
		t.Fatalf("%+v", result.Sources)
	}
	child := sourceForPath(t, result, "child/main.tofu").Dependencies
	if len(child) != 2 || child[0].Name != "hashicorp/vcs" || child[1].Name != "terraform.io/builtin/terraform" || child[1].OriginKind != "" {
		t.Fatalf("%+v", child)
	}
	parent := sourceForPath(t, result, "versions.tf").Dependencies
	if len(parent) != 1 || parent[0].Name != "integrations/github" {
		t.Fatalf("%+v", parent)
	}
}

func TestTerraformModulesAndRequirements(t *testing.T) {
	result, err := Scan(filepath.Join("..", "..", "testdata", "terraform", "modules"), nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	main := sourceForPath(t, result, "main.tf")
	if len(main.Dependencies) != 3 {
		t.Fatalf("%+v", main)
	}
	for _, d := range main.Dependencies {
		if d.SourceGroup != "module" {
			t.Fatalf("%+v", d)
		}
		switch d.Attributes["declared_name"] {
		case "network":
			if d.Name != "acme/vpc/aws" || d.VersionConstraint != "~> 2.0" || d.Attributes["source_path"] != "modules/network" {
				t.Errorf("%+v", d)
			}
		case "child":
			if d.Name != "" || d.OriginKind != OriginPath || d.Attributes["source_path"] != "./child" {
				t.Errorf("%+v", d)
			}
		case "app":
			if d.Name != "github.com/acme/foo" || d.OriginKind != OriginGit || d.Attributes["source_ref"] != "v1.2.3" || d.Version != "" {
				t.Errorf("%+v", d)
			}
		default:
			t.Errorf("%+v", d)
		}
	}
	versions := sourceForPath(t, result, "versions.tf")
	if len(versions.Dependencies) != 2 {
		t.Fatalf("%+v", versions)
	}
	for _, d := range versions.Dependencies {
		if d.Name != "hashicorp/aws" && (d.Name != "hashicorp/terraform" || d.VersionConstraint != ">= 1.5.7" || d.Scope != ScopeBuild) {
			t.Errorf("%+v", d)
		}
	}
}

func TestTerraformDockerContainerScan(t *testing.T) {
	root := t.TempDir()
	mustWriteFile(t, filepath.Join(root, "providers.tf"), `terraform {
  required_providers {
    docker = { source = "kreuzwerker/docker" }
  }
}`)
	mustWriteFile(t, filepath.Join(root, "main.tf"), `resource "docker_container" "workspace" { image = "ubuntu:22.04" }`)
	result, err := Scan(root, nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	src := sourceForPath(t, result, "main.tf")
	if len(src.Dependencies) != 1 || src.Analysis.Extraction != ExtractionComplete {
		t.Fatalf("%+v", src)
	}
	dep := src.Dependencies[0]
	if dep.PackageType != "docker" || dep.Raw != "ubuntu:22.04" || dep.Name != "ubuntu" || dep.Version != "22.04" || dep.SourceGroup != "docker_container.workspace.image" {
		t.Errorf("%+v", dep)
	}
}

func TestScanTerraformKubernetesImages(t *testing.T) {
	result, err := Scan("../../testdata/terraform/kubernetes-images", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "workload.tf")
	if s.Analysis.Extraction != ExtractionPartial || len(s.Dependencies) != 3 {
		t.Fatal(s)
	}
	dependencyByName(t, s.Dependencies, "hashicorp/kubernetes")
	for name, tag := range map[string]string{"nginx": "1.27", "busybox": "1.36"} {
		d := dependencyByName(t, s.Dependencies, name)
		if d.Version != tag || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect || d.PackageType != "docker" {
			t.Fatal(d)
		}
	}
}

func TestScanTerraformDockerPulls(t *testing.T) {
	result, err := Scan("../../testdata/terraform/docker-pulls", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "main.tf")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 4 {
		t.Fatal(s)
	}
	dependencyByName(t, s.Dependencies, "hashicorp/docker")
	for _, tc := range []struct{ name, tag, group string }{
		{"nginx", "1.27", "docker_image.web.name"},
		{"alpine", "3.20", "data.docker_registry_image.base.name"},
		{"registry.example:5000/team/app", "v2", "docker_service.app.task_spec.container_spec.image"},
	} {
		d := dependencyByName(t, s.Dependencies, tc.name)
		if d.Version != tc.tag || d.SourceGroup != tc.group || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect || d.PackageType != "docker" {
			t.Fatal(d)
		}
	}
}

func TestScanTerraformHelmRelease(t *testing.T) {
	result, err := Scan("../../testdata/terraform/helm-release", nil, mustLoadDefaultRules(t))
	if err != nil {
		t.Fatal(err)
	}
	s := sourceForPath(t, result, "main.tf")
	if s.Analysis.Extraction != ExtractionComplete || len(s.Dependencies) != 2 {
		t.Fatal(s)
	}
	dependencyByName(t, s.Dependencies, "hashicorp/helm")
	d := dependencyByName(t, s.Dependencies, "nginx")
	if d.Raw != "nginx@v1.2.3" || d.VersionConstraint != "v1.2.3" || d.SourceGroup != "helm_release.web.chart" || d.Attributes["source_url"] != "https://charts.example.org/stable" || d.Scope != ScopeRuntime || d.Relationship != RelationshipDirect || d.PackageType != "generic" {
		t.Fatal(d)
	}
}

func TestTerraformLegacyProviderWithModernSource(t *testing.T) {
	for _, split := range []bool{false, true} {
		t.Run(fmt.Sprint(split), func(t *testing.T) {
			root := t.TempDir()
			modern := `terraform {
  required_providers {
    vcs = { source = "integrations/github", version = ">= 5.0" }
  }
}
`
			legacy := `provider "vcs" { version = "< 7.0" }
resource "vcs_project" "example" {}
`
			if split {
				mustWriteFile(t, filepath.Join(root, "versions.tf"), modern)
			} else {
				legacy = modern + legacy
			}
			mustWriteFile(t, filepath.Join(root, "main.tf"), legacy)
			got, err := Scan(root, nil, mustLoadDefaultRules(t))
			if err != nil {
				t.Fatal(err)
			}
			versions := map[string]bool{}
			for _, s := range got.Sources {
				for _, d := range s.Dependencies {
					if d.Name != "integrations/github" {
						t.Fatal(d)
					}
					versions[d.VersionConstraint] = true
				}
			}
			if len(versions) != 2 || !versions[">= 5.0"] || !versions["< 7.0"] {
				t.Fatal(got.Sources)
			}
		})
	}
}
