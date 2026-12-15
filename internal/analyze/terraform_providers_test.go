package analyze

import "testing"

func TestTerraformProviderRequirements(t *testing.T) {
	result, err := (terraformProvidersParser{}).Analyze("versions.tf", []byte(`
terraform {
  required_providers {
    custom = {
      source = "Example.org/Acme/custom"
      version = "~> 2.0"
      configuration_aliases = [custom.west]
    }
    aws = ">= 5"
    bad = { source = var.provider }
  }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) != 1 || len(result.Dependencies) != 2 {
		t.Fatalf("%+v", result)
	}
	custom, aws := result.Dependencies[0], result.Dependencies[1]
	if custom.Name != "example.org/acme/custom" || custom.Attributes["declared_name"] != "custom" || custom.VersionConstraint != "~> 2.0" || custom.Version != "" || custom.Raw != "Example.org/Acme/custom@~> 2.0" {
		t.Fatalf("%+v", custom)
	}
	if aws.Name != "hashicorp/aws" || aws.VersionConstraint != ">= 5" {
		t.Fatalf("%+v", aws)
	}
}

func TestTofuDynamicModules(t *testing.T) {
	result, err := (terraformProvidersParser{}).Analyze("main.tofu", []byte(`
terraform { required_version = "1.9.0" }
module "unknown" { source = var.src }
module "known" {
  source = "example.org/team/project/aws"
  version = var.version
}
`))
	if err != nil {
		t.Fatal(err)
	}
	if result.Analysis.Extraction != ExtractionPartial || len(result.Diagnostics) == 0 || len(result.Dependencies) != 2 {
		t.Fatalf("%+v", result)
	}
	if result.Dependencies[0].Name != "example.org/team/project/aws" || result.Dependencies[0].VersionConstraint != "" || result.Dependencies[1].Name != "opentofu/opentofu" {
		t.Fatalf("%+v", result.Dependencies)
	}
}

func TestTerraformDockerContainer(t *testing.T) {
	const digest = "sha256:0123456789abcdef0123456789abcdef0123456789abcdef0123456789abcdef"
	result, err := (terraformProvidersParser{}).Analyze("main.tofu", []byte(`
resource "docker_container" "app" { image = "registry.example:5000/org/app:v2@`+digest+`" }
resource "docker_container" "dynamic" { image = "repo:${var.tag}" }
resource "docker_container" "local" { image = docker_image.test.image_id }
resource "docker_container" "id" { image = "`+digest+`" }
resource "docker_container" "bad" { image = "bad tag" }
data "docker_container" "inspect" { image = "ignored:1" }
resource "docker_network" "other" { image = "ignored:2" }
`))
	if err != nil || len(result.Dependencies) != 2 || len(result.Diagnostics) != 4 || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("%+v %v", result, err)
	}
	for _, dep := range result.Dependencies {
		if dep.SourceGroup == "implied_providers" && dep.Name == "hashicorp/docker" {
			continue
		}
		if dep.Name != "registry.example:5000/org/app" || dep.Version != "v2" || dep.Attributes["digest"] != digest || dep.SourceGroup != "docker_container.app.image" || dep.Scope != ScopeRuntime || dep.Relationship != RelationshipDirect || dep.OriginKind != OriginRegistry {
			t.Errorf("%+v", dep)
		}
	}
}
