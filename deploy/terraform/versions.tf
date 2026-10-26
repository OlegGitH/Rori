terraform {
  required_version = ">= 1.9.0"
  required_providers {
    google = {
      source  = "hashicorp/google",
      version = "~> 7.35"
    }
    google-beta = {
      source  = "hashicorp/google-beta",
      version = "~> 7.35"
    }
    random = {
      source  = "hashicorp/random",
      version = "~> 3.7"
    }
  }
}
provider "google" {
  project = var.project_id
  region  = var.primary_region
}
provider "google-beta" {
  project = var.project_id
  region  = var.primary_region
}
