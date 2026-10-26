locals {
  enabled_services = {
    for name, service in local.services : name => service if var.include_project_apps || contains(["api", "console"], name)
  }
}
check "private_app_bindings" {
  assert {
    condition     = !var.include_project_apps || (can(regex("^[A-Za-z0-9_-]{1,128}$", var.radar_project_id)) && can(regex("^[A-Za-z0-9_-]{1,128}$", var.fly_brain_project_id)))
    error_message = "Private project apps require exact project bindings and deployed access verification."
  }
}
resource "google_service_account" "project_web" {
  for_each     = toset(["radar", "fly-brain"])
  account_id   = "${local.prefix}-${each.key}"
  display_name = "Isolated ${each.key} web runtime"
}
# Vault ciphertext must remain decryptable from either region. Database CMEK
# keys remain region-specific; this distinct multi-region key protects the vault.
resource "google_kms_key_ring" "vault" {
  name     = "${local.prefix}-vault"
  location = "europe"
}
resource "google_kms_crypto_key" "vault" {
  name            = "credentials"
  key_ring        = google_kms_key_ring.vault.id
  rotation_period = "7776000s"
  lifecycle {
    prevent_destroy = true
  }
}
resource "google_redis_instance" "dr" {
  name                    = "${local.prefix}-redis-dr"
  region                  = var.dr_region
  tier                    = "STANDARD_HA"
  memory_size_gb          = 5
  redis_version           = "REDIS_7_2"
  authorized_network      = google_compute_network.main.id
  transit_encryption_mode = "SERVER_AUTHENTICATION"
  auth_enabled            = true
  redis_configs = {
    maxmemory-policy = "noeviction"
  }
}
resource "google_secret_manager_secret" "redis_ca" {
  secret_id = "${local.prefix}-redis-ca"
  replication {
    auto {
    }
  }
}
resource "google_secret_manager_secret_version" "redis_ca" {
  secret      = google_secret_manager_secret.redis_ca.id
  secret_data = join("\n", [for ca in google_redis_instance.limits.server_ca_certs : ca.cert])
}
resource "google_secret_manager_secret" "redis_ca_dr" {
  secret_id = "${local.prefix}-redis-ca-dr"
  replication {
    auto {
    }
  }
}
resource "google_secret_manager_secret_version" "redis_ca_dr" {
  secret      = google_secret_manager_secret.redis_ca_dr.id
  secret_data = join("\n", [for ca in google_redis_instance.dr.server_ca_certs : ca.cert])
}
locals {
  regional_secret_access = {
    api_dr_db = {
      account = google_service_account.api.email,
      secret  = google_secret_manager_secret.secrets["database-url-dr"].secret_id
    }
    worker_dr_db = {
      account = google_service_account.worker.email,
      secret  = google_secret_manager_secret.secrets["database-url-dr"].secret_id
    }
    migration_dr_db = {
      account = google_service_account.migration.email,
      secret  = google_secret_manager_secret.secrets["migration-database-url-dr"].secret_id
    }
    api_ca = {
      account = google_service_account.api.email,
      secret  = google_secret_manager_secret.redis_ca.secret_id
    }
    worker_ca = {
      account = google_service_account.worker.email,
      secret  = google_secret_manager_secret.redis_ca.secret_id
    }
    api_ca_dr = {
      account = google_service_account.api.email,
      secret  = google_secret_manager_secret.redis_ca_dr.secret_id
    }
    worker_ca_dr = {
      account = google_service_account.worker.email,
      secret  = google_secret_manager_secret.redis_ca_dr.secret_id
    }
  }
}
resource "google_secret_manager_secret_iam_member" "regional" {
  for_each  = local.regional_secret_access
  project   = var.project_id
  secret_id = each.value.secret
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${each.value.account}"
}
resource "google_cloud_run_v2_job" "migration" {
  binary_authorization {
    policy = var.binary_authorization_policy
  }
  name                = "${local.prefix}-migrate"
  location            = var.primary_region
  deletion_protection = true
  template {
    template {
      service_account = google_service_account.migration.email
      max_retries     = 0
      timeout         = "900s"
      vpc_access {
        network_interfaces {
          network    = google_compute_network.main.name
          subnetwork = google_compute_subnetwork.primary.name
        }
        egress = "PRIVATE_RANGES_ONLY"
      }
      containers {
        image   = var.images.api
        command = ["/app/jarvisd"]
        args    = ["migrate"]
        env {
          name  = "JARVIS_ENV"
          value = "production"
        }
        volume_mounts {
          name       = "database-ca"
          mount_path = "/var/run/rori/database-ca"
        }
        env {
          name = "DATABASE_URL"
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.secrets["migration-database-url"].secret_id
              version = var.secret_versions["migration-database-url"]
            }
          }
        }
      }
      volumes {
        name = "database-ca"
        secret {
          secret = google_secret_manager_secret.database_ca["primary"].secret_id
          items {
            version = google_secret_manager_secret_version.database_ca["primary"].version
            path    = "ca.pem"
          }
        }
      }
    }
  }
}
resource "google_cloud_run_v2_worker_pool" "workers_dr" {
  binary_authorization {
    policy = var.binary_authorization_policy
  }
  lifecycle {
    precondition {
      condition     = var.active_region != "dr" || var.dr_database_promoted
      error_message = "DR workers cannot execute before separately verified writable database promotion."
    }
  }
  provider     = google-beta
  name         = "${local.prefix}-temporal-dr"
  location     = var.dr_region
  launch_stage = "BETA"
  scaling {
    manual_instance_count = var.active_region == "dr" ? 2 : 0
  }
  template {
    service_account = google_service_account.worker.email
    vpc_access {
      network_interfaces {
        network    = google_compute_network.main.name
        subnetwork = google_compute_subnetwork.dr.name
      }
      egress = "PRIVATE_RANGES_ONLY"
    }
    containers {
      image   = var.images.worker
      command = ["/app/jarvisd"]
      args    = ["worker"]
      resources {
        limits = {
          cpu    = "2",
          memory = "2Gi"
        }
      }
      volume_mounts {
        name       = "database-ca"
        mount_path = "/var/run/rori/database-ca"
      }
      volume_mounts {
        name       = "redis-ca"
        mount_path = "/var/run/rori/redis-ca"
      }
      env {
        name  = "REDIS_CA_CERT_FILE"
        value = "/var/run/rori/redis-ca/ca.pem"
      }
      env {
        name  = "JARVIS_ENV"
        value = "production"
      }
      env {
        name  = "TEMPORAL_ADDRESS"
        value = var.temporal_address
      }
      env {
        name  = "TEMPORAL_NAMESPACE"
        value = var.temporal_namespace
      }
      env {
        name  = "TEMPORAL_SERVER_NAME"
        value = var.temporal_server_name
      }
      env {
        name = "REDIS_URL"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.secrets["redis-url-dr"].secret_id
            version = google_secret_manager_secret_version.redis_url_dr.version
          }
        }
      }
      env {
        name  = "JARVIS_KMS_KEY"
        value = google_kms_crypto_key.vault.id
      }
      env {
        name = "DATABASE_URL"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.secrets["database-url-dr"].secret_id
            version = var.secret_versions["database-url-dr"]
          }
        }
      }
      env {
        name = "TEMPORAL_API_KEY"
        value_source {
          secret_key_ref {
            secret  = google_secret_manager_secret.secrets["temporal-api-key"].secret_id
            version = var.secret_versions["temporal-api-key"]
          }
        }
      }
    }
    volumes {
      name = "database-ca"
      secret {
        secret = google_secret_manager_secret.database_ca["dr"].secret_id
        items {
          version = google_secret_manager_secret_version.database_ca["dr"].version
          path    = "ca.pem"
        }
      }
    }
    volumes {
      name = "redis-ca"
      secret {
        secret = google_secret_manager_secret.redis_ca_dr.secret_id
        items {
          version = google_secret_manager_secret_version.redis_ca_dr.version
          path    = "ca.pem"
        }
      }
    }
  }
}
resource "google_project_service_identity" "sql" {
  provider   = google-beta
  project    = var.project_id
  service    = "sqladmin.googleapis.com"
  depends_on = [google_project_service.apis]
}
resource "google_kms_crypto_key_iam_member" "sql_service" {
  for_each = {
    primary = google_kms_crypto_key.data.id,
    dr      = google_kms_crypto_key.dr.id
  }
  crypto_key_id = each.value
  role          = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
  member        = "serviceAccount:${google_project_service_identity.sql.email}"
}
# AUTH strings are supplied only through immutable Secret Manager versions;
# plaintext URLs never enter Cloud Run env values or web identities.
resource "google_secret_manager_secret_version" "redis_url" {
  secret      = google_secret_manager_secret.secrets["redis-url"].id
  secret_data = "rediss://:${urlencode(google_redis_instance.limits.auth_string)}@${google_redis_instance.limits.host}:${google_redis_instance.limits.port}"
}
resource "google_secret_manager_secret_version" "redis_url_dr" {
  secret      = google_secret_manager_secret.secrets["redis-url-dr"].id
  secret_data = "rediss://:${urlencode(google_redis_instance.dr.auth_string)}@${google_redis_instance.dr.host}:${google_redis_instance.dr.port}"
}
resource "google_secret_manager_secret" "database_ca" {
  for_each  = toset(["primary", "dr"])
  secret_id = "${local.prefix}-database-ca-${each.key}"
  replication {
    auto {
    }
  }
}
resource "google_secret_manager_secret_version" "database_ca" {
  for_each    = toset(["primary", "dr"])
  secret      = google_secret_manager_secret.database_ca[each.key].id
  secret_data = join("\n", [for ca in(each.key == "primary" ? google_sql_database_instance.primary.server_ca_cert : google_sql_database_instance.dr.server_ca_cert) : ca.cert])
}
resource "google_secret_manager_secret_iam_member" "database_ca" {
  for_each = {
    api_primary       = "primary",
    api_dr            = "dr",
    worker_primary    = "primary",
    worker_dr         = "dr",
    migration_primary = "primary"
  }
  project   = var.project_id
  secret_id = google_secret_manager_secret.database_ca[each.value].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${startswith(each.key, "api") ? google_service_account.api.email : (startswith(each.key, "worker") ? google_service_account.worker.email : google_service_account.migration.email)}"
}
resource "google_secret_manager_secret_iam_member" "redis_auth" {
  for_each = {
    api_primary    = "redis-url",
    api_dr         = "redis-url-dr",
    worker_primary = "redis-url",
    worker_dr      = "redis-url-dr"
  }
  project   = var.project_id
  secret_id = google_secret_manager_secret.secrets[each.value].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${startswith(each.key, "api") ? google_service_account.api.email : google_service_account.worker.email}"
}
