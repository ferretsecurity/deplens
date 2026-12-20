resource "helm_release" "web" {
  name       = "frontend"
  repository = "https://charts.example.org/stable"
  chart      = "nginx"
  version    = "v1.2.3"
}
