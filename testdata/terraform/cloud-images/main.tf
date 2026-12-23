resource "aws_ecs_task_definition" "api" {
  container_definitions = jsonencode([{ image = "demo/api:2" }])
}
