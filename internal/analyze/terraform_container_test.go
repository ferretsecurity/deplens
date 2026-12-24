package analyze

import (
	"slices"
	"testing"
)

func TestTerraformCloudContainerImages(t *testing.T) {
	content := `resource "aws_ecs_task_definition" "app" {
  container_definitions = jsonencode([
    { image = "app:2", name = var.name, environment = [{ image = "wrong" }] },
    { image = var.image }
  ])
}
resource "aws_batch_job_definition" "job" {
 container_properties = <<JSON
{"image":"job:1","environment":[{"image":"unrelated"}]}
JSON
}
resource "google_cloud_run_v2_job" "job" {
 template {
  template {
   containers { image = "google:3" }
   volumes { image = "wrong" }
  }
 }
}
resource "aws_apprunner_service" "app" {
 source_configuration {
  image_repository { image_identifier = "app:4" }
 }
}
resource "other" "test" {
 container_definitions = jsonencode([{image="wrong"}])
}
resource "aws_ecs_task_definition" "dynamic" {
 container_definitions = jsonencode([{image="wrong", (var.key)="dynamic"}])
}
`
	result, err := (terraformProvidersParser{}).Analyze("fixture.tf", []byte(content))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, d := range result.Dependencies {
		if d.PackageType == "docker" {
			got = append(got, d.Raw+" "+d.SourceGroup)
		}
	}
	slices.Sort(got)
	want := []string{"app:2 aws_ecs_task_definition.app.container_definitions[0].image", "app:4 aws_apprunner_service.app.source_configuration[0].image_repository[0].image_identifier", "google:3 google_cloud_run_v2_job.job.template[0].template[0].containers[0].image", "job:1 aws_batch_job_definition.job.container_properties.image"}
	if !slices.Equal(got, want) || result.Analysis.Extraction != ExtractionPartial {
		t.Fatalf("images: %+v, analysis: %+v", got, result.Analysis)
	}
}
