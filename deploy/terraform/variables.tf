variable "project_id" {
  type = string
}
variable "primary_region" {
  type    = string
  default = "europe-west1"
}
variable "dr_region" {
  type    = string
  default = "europe-west4"
}
variable "environment" {
  type    = string
  default = "beta"
}
variable "images" {
  type = object({
    api       = string,
    console   = string,
    radar     = string,
    fly_brain = string,
    worker    = string
  })
  validation {
    condition     = alltrue([for image in values(var.images) : can(regex("@sha256:[0-9a-f]{64}$", image))])
    error_message = "Every runtime, worker and migration image requires an immutable sha256 digest."
  }
}
variable "domains" {
  type = object({
    console   = string,
    api       = string,
    radar     = string,
    fly_brain = string
  })
}
variable "temporal_address" {
  type = string
}
variable "temporal_namespace" {
  type = string
}
variable "temporal_server_name" {
  type = string
}
variable "workos_issuer" {
  type = string
}
variable "workos_audience" {
  type = string
}
variable "workos_client_id" {
  type = string
}
variable "workos_jwks_url" {
  type        = string
  description = "Exact HTTPS signing-key endpoint from WorkOS, e.g. https://api.workos.com/sso/jwks/client_..."
  validation {
    condition     = can(regex("^https://[^/?#@]+(/[^#]*)?$", var.workos_jwks_url))
    error_message = "Use an explicit HTTPS JWKS URL; issuer discovery is not a release contract."
  }
}
variable "secret_versions" {
  type        = map(string)
  description = "Approved numeric Secret Manager versions; never latest. Database and migration URLs use different credentials."
  validation {
    condition     = alltrue([for version in values(var.secret_versions) : can(regex("^[1-9][0-9]*$", version))])
    error_message = "Pin every secret reference to a numeric version."
  }
}
variable "include_project_apps" {
  type        = bool
  default     = false
  description = "Opt in only after Radar and Fly-Brain project access tests pass on the deployed origins."
}
variable "radar_project_id" {
  type    = string
  default = ""
}
variable "fly_brain_project_id" {
  type    = string
  default = ""
}
variable "active_region" {
  type    = string
  default = "primary"
  validation {
    condition     = contains(["primary", "dr"], var.active_region)
    error_message = "Choose primary or dr; promotion is a separate reviewed operation."
  }
}
variable "dr_database_promoted" {
  type        = bool
  default     = false
  description = "Operator attestation after actual writable DR database promotion and recovery validation."
}
variable "binary_authorization_policy" {
  type        = string
  description = "Pre-created and independently tested Cloud Run policy requiring the approved release signatures/provenance. No allow-all default or breakglass."
  validation {
    condition     = can(regex("^projects/[^/]+/platforms/cloudRun/[^/]+$", var.binary_authorization_policy))
    error_message = "A reviewed, enforced Cloud Run Binary Authorization policy resource is required."
  }
}
variable "primary_reestablished" {
  type        = bool
  default     = false
  description = "Separate operator attestation after primary resynchronization, writable DB verification, fencing and reviewed failback. Never set merely to bypass a failed plan."
}
