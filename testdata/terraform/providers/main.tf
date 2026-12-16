terraform {
  required_providers {
    kubectl       = { source = "alekc/kubectl" }
    semvers       = { source = "anapsix/semvers" }
    azurecaf      = { source = "aztfmod/azurecaf" }
    alz           = { source = "Azure/alz" }
    azapi         = { source = "azure/azapi" }
    flux          = { source = "fluxcd/flux" }
    archive       = { source = "hashicorp/archive" }
    assert        = { source = "hashicorp/assert" }
    aws           = { source = "hashicorp/aws" }
    azuread       = { source = "hashicorp/azuread" }
    azurerm       = { source = "hashicorp/azurerm" }
    cloudinit     = { source = "hashicorp/cloudinit" }
    external      = { source = "hashicorp/external" }
    legacy-github = { source = "hashicorp/github" }
    google        = { source = "hashicorp/google" }
    google-beta   = { source = "hashicorp/google-beta" }
    helm          = { source = "hashicorp/helm" }
    http          = { source = "hashicorp/http" }
    kubernetes    = { source = "hashicorp/kubernetes" }
    local         = { source = "hashicorp/local" }
    null          = { source = "hashicorp/null" }
    random        = { source = "hashicorp/random" }
    time          = { source = "hashicorp/time" }
    tls           = { source = "hashicorp/tls" }
    hcloud        = { source = "hetznercloud/hcloud" }
    github        = { source = "integrations/github" }
    deepmerge     = { source = "isometry/deepmerge" }
    ssh           = { source = "loafoe/ssh" }
    oci           = { source = "oracle/oci" }
    talos         = { source = "siderolabs/talos" }
  }
}

provider "consul" {}
data "template_file" "example" {}
resource "terraform_data" "example" {}
