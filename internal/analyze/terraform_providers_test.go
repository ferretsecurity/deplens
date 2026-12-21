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

func TestTerraformKubernetesContainerPaths(t *testing.T) {
	got, err := (terraformProvidersParser{}).Analyze("pods.tofu", []byte(`
resource "kubernetes_pod" "app" {
  container { image = "unrelated:1" }
  spec {
    container { image = "alpine:3" }
    container { image = "example/app:2" }
    volume { image = "unrelated:2" }
  }
}
resource "kubernetes_cron_job_v1" "backup" {
  spec {
    job_template {
      spec {
        template {
          spec {
            init_container { image = "busybox:1" }
          }
        }
      }
    }
  }
}
data "kubernetes_pod" "imported" {
  spec {
    container { image = "unrelated:3" }
  }
}
`))
	if err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"kubernetes_pod.app.spec.container[0].image":                                                 "alpine:3",
		"kubernetes_pod.app.spec.container[1].image":                                                 "example/app:2",
		"kubernetes_cron_job_v1.backup.spec.job_template.spec.template.spec.init_container[0].image": "busybox:1",
	}
	for _, d := range got.Dependencies {
		if d.PackageType != "docker" {
			continue
		}
		if want[d.SourceGroup] != d.Raw || d.Raw == "" {
			t.Fatal(d)
		}
		delete(want, d.SourceGroup)
	}
	if len(want) != 0 {
		t.Fatal(want)
	}
}

func TestTerraformDockerImageContext(t *testing.T) {
	got, err := (terraformProvidersParser{}).Analyze("images.tofu", []byte(`
resource "docker_image" "built" {
 name = "output:1"
 dynamic "build" {
   for_each = var.sources
   content { context = build.value }
 }
}
resource "docker_image" "unknown" { name = var.image }
resource "docker_registry_image" "push" { name = "output:2" }
data "docker_image" "local" { name = "output:3" }
resource "docker_service" "web" {
 image = "output:4"
 container_spec { image = "output:5" }
 task_spec {
  container_spec { image = "busybox:1" }
 }
}
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial {
		t.Fatal(got, err)
	}
	var images []string
	for _, d := range got.Dependencies {
		if d.PackageType == "docker" {
			images = append(images, d.Raw)
		}
	}
	if len(images) != 1 || images[0] != "busybox:1" {
		t.Fatal(images)
	}
}

func TestTerraformHelmReleaseContext(t *testing.T) {
	got, err := (terraformProvidersParser{}).Analyze("charts.tofu", []byte(`
resource "helm_release" "oci" {
 name = var.release
 chart = "remote"
 repository = "oci://registry.example/charts"
 version = var.constraint
}
resource "helm_release" "local" {
 name = "test"
 chart = "./local"
 repository = "https://example.org"
}
resource "helm_release" "private" {
 name = "test"
 chart = "private"
 repository = "https://token@example.org"
}
data "helm_release" "lookup" {
 name = "test"
 chart = "lookup"
 repository = "https://example.org"
}
`))
	if err != nil || got.Analysis.Extraction != ExtractionPartial || len(got.Dependencies) != 2 {
		t.Fatal(got, err)
	}
	d := dependencyByName(t, got.Dependencies, "remote")
	if d.Raw != "remote" || d.VersionConstraint != "" || d.Attributes["source_url"] != "oci://registry.example/charts" {
		t.Fatal(d)
	}
}

func TestTerraformLegacyProviderVersions(t *testing.T) {
	for _, tc := range []struct {
		name, version string
		partial       bool
	}{
		{"literal", `"~> 5.0"`, false},
		{"dynamic", `var.version`, true},
		{"empty", `""`, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := (terraformProvidersParser{}).Analyze("main.tf", []byte("provider \"aws\" { version = "+tc.version+" }\nresource \"aws_instance\" \"app\" {}\n"))
			if err != nil || len(got.Dependencies) != 1 {
				t.Fatal(got, err)
			}
			d := got.Dependencies[0]
			if d.Name != "hashicorp/aws" || d.SourceGroup != "implied_providers" {
				t.Fatal(d)
			}
			if tc.partial {
				if got.Analysis.Extraction != ExtractionPartial || len(got.Diagnostics) == 0 || d.VersionConstraint != "" {
					t.Fatal(got)
				}
			} else if d.VersionConstraint != "~> 5.0" || got.Analysis.Extraction != ExtractionComplete {
				t.Fatal(got)
			}
		})
	}
}

func TestTerraformMultipleLegacyProviderConstraints(t *testing.T) {
	got, err := (terraformProvidersParser{}).Analyze("main.tf", []byte(`
provider "aws" { version = ">= 5.0" }
provider "aws" {
  alias = "west"
  version = "< 6.0"
}
resource "aws_instance" "app" {}
`))
	if err != nil || len(got.Dependencies) != 2 || got.Analysis.Extraction != ExtractionComplete {
		t.Fatal(got, err)
	}
	versions := map[string]bool{}
	for _, d := range got.Dependencies {
		versions[d.VersionConstraint] = true
	}
	if !versions[">= 5.0"] || !versions["< 6.0"] {
		t.Fatal(got)
	}
}
