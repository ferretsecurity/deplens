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
