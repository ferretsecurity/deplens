package analyze

import (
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
