module "network" {
  source = "acme/vpc/aws//modules/network"
  version = "~> 2.0"
}
module "child" { source = "./child" }
module "app" { source = "git::https://github.com/acme/foo.git//modules/app?ref=v1.2.3" }
resource "aws_instance" "web" {}
