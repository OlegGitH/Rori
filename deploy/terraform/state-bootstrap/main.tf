terraform {
  required_version = ">= 1.9.0"
  required_providers {
    google = { source = "hashicorp/google", version = "~> 7.35" }
  }
}
provider "google" {
  project = var.project_id
}
variable "project_id" {
  type = string
}
variable "bucket_name" {
  type = string
  validation {
    condition     = can(regex("^[a-z][a-z0-9-]{2,61}[a-z0-9]$", var.bucket_name))
    error_message = "Use an approved globally unique bucket name."
  }
}
variable "state_writers" {
  type = set(string)
  validation {
    condition     = length(var.state_writers) > 0 && alltrue([for member in var.state_writers : can(regex("^(serviceAccount|group):[^[:space:]]+@[^[:space:]]+$", member))])
    error_message = "Provide explicit service-account/group state writers; public principals are forbidden."
  }
}
resource "google_project_service" "apis" {
  for_each           = toset(["storage.googleapis.com", "cloudkms.googleapis.com"])
  service            = each.value
  disable_on_destroy = false
}
resource "google_kms_key_ring" "state" {
  name       = "rori-state"
  location   = "europe"
  depends_on = [google_project_service.apis]
}
resource "google_kms_crypto_key" "state" {
  name            = "state"
  key_ring        = google_kms_key_ring.state.id
  rotation_period = "7776000s"
  lifecycle { prevent_destroy = true }
}
data "google_storage_project_service_account" "agent" {
  project    = var.project_id
  depends_on = [google_project_service.apis]
}
resource "google_kms_crypto_key_iam_member" "storage" {
  crypto_key_id = google_kms_crypto_key.state.id
  role          = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
  member        = "serviceAccount:${data.google_storage_project_service_account.agent.email_address}"
}
resource "google_storage_bucket" "state" {
  name                        = var.bucket_name
  location                    = "EU"
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"
  force_destroy               = false
  versioning { enabled = true }
  soft_delete_policy { retention_duration_seconds = 604800 }
  encryption { default_kms_key_name = google_kms_crypto_key.state.id }
  lifecycle { prevent_destroy = true }
  depends_on = [google_kms_crypto_key_iam_member.storage]
}
resource "google_storage_bucket_iam_member" "writers" {
  for_each = var.state_writers
  bucket   = google_storage_bucket.state.name
  role     = "roles/storage.objectAdmin"
  member   = each.value
}
output "backend_configuration" {
  value = {
    bucket             = google_storage_bucket.state.name
    prefix             = "rori/platform/beta"
    kms_encryption_key = google_kms_crypto_key.state.id
  }
}
