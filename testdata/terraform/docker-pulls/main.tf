resource "docker_image" "web" {
  name = "nginx:1.27"
}

data "docker_registry_image" "base" {
  name = "alpine:3.20"
}

resource "docker_service" "app" {
  task_spec {
    container_spec {
      image = "registry.example:5000/team/app:v2"
    }
  }
}

resource "docker_image" "local" {
  name = "local-output:latest"
  build {
    context = "."
  }
}
