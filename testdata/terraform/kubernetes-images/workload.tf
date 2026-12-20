resource "kubernetes_deployment_v1" "web" {
  spec {
    template {
      spec {
        init_container { image = "busybox:1.36" }
        container { image = "nginx:1.27" }
        container { image = var.sidecar }
      }
    }
  }
}
