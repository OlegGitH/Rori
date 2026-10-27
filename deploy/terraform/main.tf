locals {
  prefix = "jarvis-${var.environment}"
  services = {
    api = {
      image = var.images.api,
      port  = 8080,
      host  = var.domains.api
    }
    console = {
      image = var.images.console,
      port  = 3000,
      host  = var.domains.console
    }
    radar = {
      image = var.images.radar,
      port  = 3100,
      host  = var.domains.radar
    }
    fly-brain = {
      image = var.images.fly_brain,
      port  = 3200,
      host  = var.domains.fly_brain
    }
  }
  secret_ids = toset(["redis-url", "redis-url-dr", "database-url", "migration-database-url", "database-url-dr", "migration-database-url-dr", "workos-api-key", "workos-cookie-password", "workos-webhook-secret", "temporal-api-key", "vault-kms-bootstrap"])
  service_env = {
    api = {
      JARVIS_ENV                     = "production"
      JARVIS_LISTEN                  = "0.0.0.0:8080"
      REDIS_CA_CERT_FILE             = "/var/run/rori/redis-ca/ca.pem"
      JARVIS_DISABLE_BOOTSTRAP_TOKEN = "true"
      JARVIS_PROJECT_APPS            = var.include_project_apps ? "radar,fly-brain" : "none"
      TEMPORAL_ADDRESS               = var.temporal_address
      TEMPORAL_NAMESPACE             = var.temporal_namespace
      TEMPORAL_SERVER_NAME           = var.temporal_server_name
      WORKOS_ISSUER                  = var.workos_issuer
      WORKOS_AUDIENCE                = var.workos_audience
      WORKOS_JWKS_URL                = var.workos_jwks_url
      JARVIS_KMS_KEY                 = google_kms_crypto_key.vault.id
      MISSION_CONTROL_PUBLIC_URL     = "https://${var.domains.console}"
    }
    console = {
      JARVIS_API_URL             = "https://${var.domains.api}"
      WORKOS_CLIENT_ID           = var.workos_client_id
      JARVIS_ENV                 = "production"
      MISSION_CONTROL_PUBLIC_URL = "https://${var.domains.console}"
      WORKOS_REDIRECT_URI        = "https://${var.domains.console}/auth/callback"
      RADAR_APP_PUBLIC_URL       = "https://${var.domains.radar}"
      FLY_BRAIN_PUBLIC_URL       = "https://${var.domains.fly_brain}"
    }
    radar = {
      JARVIS_API_URL             = "https://${var.domains.api}"
      RADAR_PROJECT_ID           = var.radar_project_id
      RADAR_PUBLIC_URL           = "https://${var.domains.radar}"
      MISSION_CONTROL_PUBLIC_URL = "https://${var.domains.console}"
    }
    fly-brain = {
      JARVIS_API_URL       = "https://${var.domains.api}"
      FLY_BRAIN_PROJECT_ID = var.fly_brain_project_id
      FLY_BRAIN_PUBLIC_URL = "https://${var.domains.fly_brain}"
    }
  }
  service_secret_env = {
    api = {
      DATABASE_URL          = "database-url"
      REDIS_URL             = "redis-url"
      WORKOS_API_KEY        = "workos-api-key"
      WORKOS_WEBHOOK_SECRET = "workos-webhook-secret"
      TEMPORAL_API_KEY      = "temporal-api-key"
    }
    console = {
      WORKOS_API_KEY         = "workos-api-key"
      WORKOS_COOKIE_PASSWORD = "workos-cookie-password"
    }
    radar = {
    }
    fly-brain = {
    }
  }
}
resource "google_project_service" "apis" {
  for_each           = toset(["run.googleapis.com", "sqladmin.googleapis.com", "redis.googleapis.com", "secretmanager.googleapis.com", "cloudkms.googleapis.com", "compute.googleapis.com", "servicenetworking.googleapis.com", "artifactregistry.googleapis.com"])
  service            = each.key
  disable_on_destroy = false
}
resource "google_compute_network" "main" {
  name                    = local.prefix
  auto_create_subnetworks = false
  depends_on              = [google_project_service.apis]
}
resource "google_compute_subnetwork" "primary" {
  name                     = "${local.prefix}-primary"
  region                   = var.primary_region
  network                  = google_compute_network.main.id
  ip_cidr_range            = "10.40.0.0/20"
  private_ip_google_access = true
}
resource "google_compute_subnetwork" "dr" {
  name                     = "${local.prefix}-dr"
  region                   = var.dr_region
  network                  = google_compute_network.main.id
  ip_cidr_range            = "10.41.0.0/20"
  private_ip_google_access = true
}
resource "google_compute_global_address" "private_services" {
  name          = "${local.prefix}-private-services"
  purpose       = "VPC_PEERING"
  address_type  = "INTERNAL"
  prefix_length = 16
  network       = google_compute_network.main.id
}
resource "google_service_networking_connection" "private_services" {
  network                 = google_compute_network.main.id
  service                 = "servicenetworking.googleapis.com"
  reserved_peering_ranges = [google_compute_global_address.private_services.name]
}
resource "google_kms_key_ring" "main" {
  name     = local.prefix
  location = var.primary_region
}
resource "google_kms_crypto_key" "data" {
  name            = "data"
  key_ring        = google_kms_key_ring.main.id
  rotation_period = "7776000s"
  lifecycle {
    prevent_destroy = true
  }
}
resource "google_kms_key_ring" "dr" {
  name     = "${local.prefix}-dr"
  location = var.dr_region
}
resource "google_kms_crypto_key" "dr" {
  name            = "data"
  key_ring        = google_kms_key_ring.dr.id
  rotation_period = "7776000s"
  lifecycle {
    prevent_destroy = true
  }
}
resource "google_secret_manager_secret" "secrets" {
  for_each  = local.secret_ids
  secret_id = "${local.prefix}-${each.key}"
  replication {
    auto {
    }
  }
  depends_on = [google_project_service.apis]
}
resource "google_service_account" "api" {
  account_id   = "${local.prefix}-api"
  display_name = "JARVIS API"
}
resource "google_service_account" "worker" {
  account_id   = "${local.prefix}-worker"
  display_name = "JARVIS Temporal workers"
}
resource "google_service_account" "migration" {
  account_id   = "${local.prefix}-migration"
  display_name = "JARVIS migrations"
}
resource "google_service_account" "deploy" {
  account_id   = "${local.prefix}-deploy"
  display_name = "JARVIS deployment"
}
resource "google_service_account" "backup" {
  account_id   = "${local.prefix}-backup"
  display_name = "JARVIS recovery drills"
}
resource "google_service_account" "web" {
  account_id   = "${local.prefix}-web"
  display_name = "JARVIS web applications"
}
locals {
  runtime_accounts = {
    api       = google_service_account.api.email
    console   = google_service_account.web.email
    radar     = google_service_account.project_web["radar"].email
    fly-brain = google_service_account.project_web["fly-brain"].email
  }
  secret_access = {
    api_database = {
      account = google_service_account.api.email,
      secret  = "database-url"
    }
    api_workos = {
      account = google_service_account.api.email,
      secret  = "workos-api-key"
    }
    api_webhook = {
      account = google_service_account.api.email,
      secret  = "workos-webhook-secret"
    }
    api_temporal = {
      account = google_service_account.api.email,
      secret  = "temporal-api-key"
    }
    worker_database = {
      account = google_service_account.worker.email,
      secret  = "database-url"
    }
    worker_temporal = {
      account = google_service_account.worker.email,
      secret  = "temporal-api-key"
    }
    migration_db = {
      account = google_service_account.migration.email,
      secret  = "migration-database-url"
    }
    migration_legacy = {
      account = google_service_account.migration.email,
      secret  = "vault-kms-bootstrap"
    }
    console_workos = {
      account = google_service_account.web.email,
      secret  = "workos-api-key"
    }
    console_cookie = {
      account = google_service_account.web.email,
      secret  = "workos-cookie-password"
    }
  }
}
resource "google_secret_manager_secret_iam_member" "runtime" {
  for_each  = local.secret_access
  project   = var.project_id
  secret_id = google_secret_manager_secret.secrets[each.value.secret].secret_id
  role      = "roles/secretmanager.secretAccessor"
  member    = "serviceAccount:${each.value.account}"
}
resource "google_project_iam_member" "cloudsql_client" {
  for_each = {
    api       = google_service_account.api.email,
    worker    = google_service_account.worker.email,
    migration = google_service_account.migration.email,
    backup    = google_service_account.backup.email
  }
  project = var.project_id
  role    = "roles/cloudsql.client"
  member  = "serviceAccount:${each.value}"
}
resource "google_kms_crypto_key_iam_member" "runtime_decrypt" {
  for_each = {
    api       = google_service_account.api.email,
    worker    = google_service_account.worker.email,
    migration = google_service_account.migration.email
  }
  crypto_key_id = google_kms_crypto_key.vault.id
  role          = "roles/cloudkms.cryptoKeyEncrypterDecrypter"
  member        = "serviceAccount:${each.value}"
}
resource "google_sql_database_instance" "primary" {
  name                = "${local.prefix}-postgres"
  region              = var.primary_region
  database_version    = "POSTGRES_17"
  deletion_protection = true
  encryption_key_name = google_kms_crypto_key.data.id
  settings {
    tier              = "db-perf-optimized-N-2"
    edition           = "ENTERPRISE_PLUS"
    availability_type = "REGIONAL"
    disk_type         = "PD_SSD"
    disk_autoresize   = true
    ip_configuration {
      ssl_mode                                      = "ENCRYPTED_ONLY"
      server_ca_mode                                = "GOOGLE_MANAGED_CAS_CA"
      ipv4_enabled                                  = false
      private_network                               = google_compute_network.main.id
      enable_private_path_for_google_cloud_services = true
    }
    backup_configuration {
      enabled                        = true
      start_time                     = "01:00"
      point_in_time_recovery_enabled = true
      transaction_log_retention_days = 14
      backup_retention_settings {
        retained_backups = 30
        retention_unit   = "COUNT"
      }
    }
    insights_config {
      query_insights_enabled  = true
      query_string_length     = 1024
      record_application_tags = true
    }
  }
  depends_on = [google_service_networking_connection.private_services, google_kms_crypto_key_iam_member.sql_service]
}
resource "google_sql_database_instance" "dr" {
  name                 = "${local.prefix}-postgres-dr"
  region               = var.dr_region
  database_version     = "POSTGRES_17"
  master_instance_name = google_sql_database_instance.primary.name
  deletion_protection  = true
  encryption_key_name  = google_kms_crypto_key.dr.id
  replica_configuration {
    failover_target = false
  }
  settings {
    tier      = "db-perf-optimized-N-2"
    edition   = "ENTERPRISE_PLUS"
    disk_type = "PD_SSD"
    ip_configuration {
      ssl_mode        = "ENCRYPTED_ONLY"
      server_ca_mode  = "GOOGLE_MANAGED_CAS_CA"
      ipv4_enabled    = false
      private_network = google_compute_network.main.id
    }
  }
}
resource "google_sql_database" "application" {
  name     = "jarvis"
  instance = google_sql_database_instance.primary.name
}
resource "google_redis_instance" "limits" {
  name                    = "${local.prefix}-redis"
  region                  = var.primary_region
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
resource "google_cloud_run_v2_service" "services" {
  binary_authorization {
    policy = var.binary_authorization_policy
  }
  for_each            = local.enabled_services
  name                = "${local.prefix}-${each.key}"
  location            = var.primary_region
  ingress             = "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER"
  deletion_protection = true
  template {
    service_account = local.runtime_accounts[each.key]
    timeout         = "300s"
    scaling {
      min_instance_count = var.active_region == "primary" ? (each.key == "api" ? 2 : 1) : 0
      max_instance_count = each.key == "api" ? 20 : 5
    }
    dynamic "vpc_access" {
      for_each = each.key == "api" ? [1] : []
      content {
        network_interfaces {
          network    = google_compute_network.main.name
          subnetwork = google_compute_subnetwork.primary.name
        }
        egress = "PRIVATE_RANGES_ONLY"
      }
    }
    containers {
      image   = each.value.image
      command = each.key == "api" ? ["/app/jarvisd"] : null
      args    = each.key == "api" ? ["api"] : null
      ports {
        container_port = each.value.port
      }
      resources {
        limits = {
          cpu    = each.key == "api" ? "2" : "1",
          memory = each.key == "api" ? "2Gi" : "1Gi"
        }
        cpu_idle = each.key != "api"
      }
      startup_probe {
        tcp_socket {
          port = each.value.port
        }
        period_seconds    = 5
        failure_threshold = 24
      }
      dynamic "volume_mounts" {
        for_each = each.key == "api" ? toset(["redis-ca", "database-ca"]) : toset([])
        content {
          name       = volume_mounts.value
          mount_path = "/var/run/rori/${volume_mounts.value}"
        }
      }
      dynamic "env" {
        for_each = local.service_env[each.key]
        content {
          name  = env.key
          value = env.value
        }
      }
      dynamic "env" {
        for_each = local.service_secret_env[each.key]
        content {
          name = env.key
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.secrets[env.value].secret_id
              version = env.value == "redis-url" ? google_secret_manager_secret_version.redis_url.version : (env.value == "redis-url-dr" ? google_secret_manager_secret_version.redis_url_dr.version : var.secret_versions[env.value])
            }
          }
        }
      }
    }
    dynamic "volumes" {
      for_each = each.key == "api" ? [1] : []
      content {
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
    dynamic "volumes" {
      for_each = each.key == "api" ? [true] : []
      content {
        name = "redis-ca"
        secret {
          secret = google_secret_manager_secret.redis_ca.secret_id
          items {
            version = google_secret_manager_secret_version.redis_ca.version
            path    = "ca.pem"
          }
        }
      }
    }
  }
  lifecycle {
    precondition {
      condition     = var.active_region != "primary" || !var.dr_database_promoted || var.primary_reestablished
      error_message = "Failback requires a separately re-established writable primary and reviewed fencing; do not reactivate the old primary."
    }
    precondition {
      condition     = !var.include_project_apps || (can(regex("^[A-Za-z0-9_-]{1,128}$", var.radar_project_id)) && can(regex("^[A-Za-z0-9_-]{1,128}$", var.fly_brain_project_id)))
      error_message = "Project apps require exact project bindings and deployed access verification."
    }
    precondition {
      condition     = alltrue([for image in values(var.images) : can(regex("@sha256:[0-9a-f]{64}$", image))])
      error_message = "All application images must use immutable sha256 digests."
    }
  }
  depends_on = [google_project_service.apis]
}
resource "google_cloud_run_v2_service" "dr" {
  binary_authorization {
    policy = var.binary_authorization_policy
  }
  for_each            = local.enabled_services
  name                = "${local.prefix}-${each.key}-dr"
  location            = var.dr_region
  ingress             = "INGRESS_TRAFFIC_INTERNAL_LOAD_BALANCER"
  deletion_protection = true
  template {
    service_account = local.runtime_accounts[each.key]
    scaling {
      min_instance_count = var.active_region == "dr" ? (each.key == "api" ? 2 : 1) : 0
      max_instance_count = 10
    }
    dynamic "vpc_access" {
      for_each = each.key == "api" ? [1] : []
      content {
        network_interfaces {
          network    = google_compute_network.main.name
          subnetwork = google_compute_subnetwork.dr.name
        }
        egress = "PRIVATE_RANGES_ONLY"
      }
    }
    containers {
      image   = each.value.image
      command = each.key == "api" ? ["/app/jarvisd"] : null
      args    = each.key == "api" ? ["api"] : null
      ports {
        container_port = each.value.port
      }
      resources {
        limits = {
          cpu    = "2",
          memory = "2Gi"
        }
        cpu_idle = each.key != "api"
      }
      startup_probe {
        tcp_socket {
          port = each.value.port
        }
        period_seconds    = 5
        failure_threshold = 24
      }
      dynamic "volume_mounts" {
        for_each = each.key == "api" ? toset(["redis-ca", "database-ca"]) : toset([])
        content {
          name       = volume_mounts.value
          mount_path = "/var/run/rori/${volume_mounts.value}"
        }
      }
      dynamic "env" {
        for_each = local.service_env[each.key]
        content {
          name  = env.key
          value = env.value
        }
      }
      dynamic "env" {
        for_each = {
          for k, v in local.service_secret_env[each.key] : k => v == "database-url" ? "database-url-dr" : (v == "redis-url" ? "redis-url-dr" : v)
        }
        content {
          name = env.key
          value_source {
            secret_key_ref {
              secret  = google_secret_manager_secret.secrets[env.value].secret_id
              version = env.value == "redis-url" ? google_secret_manager_secret_version.redis_url.version : (env.value == "redis-url-dr" ? google_secret_manager_secret_version.redis_url_dr.version : var.secret_versions[env.value])
            }
          }
        }
      }
    }
    dynamic "volumes" {
      for_each = each.key == "api" ? [1] : []
      content {
        name = "database-ca"
        secret {
          secret = google_secret_manager_secret.database_ca["dr"].secret_id
          items {
            version = google_secret_manager_secret_version.database_ca["dr"].version
            path    = "ca.pem"
          }
        }
      }
    }
    dynamic "volumes" {
      for_each = each.key == "api" ? [1] : []
      content {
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
  lifecycle {
    precondition {
      condition     = var.active_region != "dr" || var.dr_database_promoted
      error_message = "DR traffic requires separately verified database promotion; Terraform does not promote the replica."
    }
  }
}
resource "google_cloud_run_v2_worker_pool" "workers" {
  lifecycle {
    precondition {
      condition     = var.active_region != "primary" || !var.dr_database_promoted || var.primary_reestablished
      error_message = "Failback requires a separately re-established writable primary and reviewed fencing; do not reactivate the old primary."
    }
  }
  binary_authorization {
    policy = var.binary_authorization_policy
  }
  provider     = google-beta
  name         = "${local.prefix}-temporal"
  location     = var.primary_region
  launch_stage = "BETA"
  scaling {
    manual_instance_count = var.active_region == "primary" ? 2 : 0
  }
  template {
    service_account = google_service_account.worker.email
    vpc_access {
      network_interfaces {
        network    = google_compute_network.main.name
        subnetwork = google_compute_subnetwork.primary.name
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
            secret  = google_secret_manager_secret.secrets["redis-url"].secret_id
            version = google_secret_manager_secret_version.redis_url.version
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
            secret  = google_secret_manager_secret.secrets["database-url"].secret_id
            version = var.secret_versions["database-url"]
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
        secret = google_secret_manager_secret.database_ca["primary"].secret_id
        items {
          version = google_secret_manager_secret_version.database_ca["primary"].version
          path    = "ca.pem"
        }
      }
    }
    volumes {
      name = "redis-ca"
      secret {
        secret = google_secret_manager_secret.redis_ca.secret_id
        items {
          version = google_secret_manager_secret_version.redis_ca.version
          path    = "ca.pem"
        }
      }
    }
  }
}
resource "google_compute_security_policy" "edge" {
  name = "${local.prefix}-edge"
  rule {
    action   = "throttle"
    priority = 1000
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    rate_limit_options {
      conform_action = "allow"
      exceed_action  = "deny(429)"
      enforce_on_key = "IP"
      rate_limit_threshold {
        count        = 600
        interval_sec = 60
      }
    }
  }
  rule {
    action   = "allow"
    priority = 2147483647
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
  }
}
