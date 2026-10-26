mock_provider "google" {}
mock_provider "google-beta" {}
mock_provider "random" {}
variables {
  binary_authorization_policy = "projects/rori-release-fixture/platforms/cloudRun/release"
  project_id                  = "rori-release-fixture"
  temporal_address            = "fixture.tmprl.cloud:7233"
  temporal_namespace          = "fixture"
  temporal_server_name        = "fixture.tmprl.cloud"
  workos_issuer               = "https://api.workos.com"
  workos_audience             = "client_fixture"
  workos_client_id            = "client_fixture"
  workos_jwks_url             = "https://api.workos.com/sso/jwks/client_fixture"
  domains                     = { api = "api.example.test", console = "control.example.test", radar = "radar.example.test", fly_brain = "fly.example.test" }
  images = {
    api       = "registry.test/api@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    worker    = "registry.test/api@sha256:aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
    console   = "registry.test/console@sha256:bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"
    radar     = "registry.test/radar@sha256:cccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccccc"
    fly_brain = "registry.test/fly@sha256:dddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddddd"
  }
  secret_versions = { database-url = "3", migration-database-url = "7", database-url-dr = "5", migration-database-url-dr = "9", workos-api-key = "2", workos-cookie-password = "2", workos-webhook-secret = "2", temporal-api-key = "2" }
}
run "private_core_background_and_secrets" {
  command = plan
  assert {
    condition     = google_cloud_run_v2_service.services["api"].template[0].containers[0].resources[0].cpu_idle == false && google_cloud_run_v2_service.services["api"].template[0].scaling[0].min_instance_count == 2
    error_message = "API dispatch/maintenance must retain CPU and instances without requests."
  }
  assert {
    condition     = !contains(keys(google_cloud_run_v2_service.services), "radar") && !contains(keys(google_cloud_run_v2_service.services), "fly-brain")
    error_message = "Unverified project apps must be excluded by default."
  }
  assert {
    condition     = google_cloud_run_v2_worker_pool.workers.scaling[0].manual_instance_count == 2 && google_cloud_run_v2_worker_pool.workers_dr.scaling[0].manual_instance_count == 0
    error_message = "Only the chosen region may execute provider work."
  }
  assert {
    condition     = one([for env in google_cloud_run_v2_job.migration.template[0].template[0].containers[0].env : env if env.name == "DATABASE_URL"]).value_source[0].secret_key_ref[0].version == "7"
    error_message = "Migration must use its dedicated pinned credential version."
  }
  assert {
    condition     = local.service_env.api.WORKOS_JWKS_URL == "https://api.workos.com/sso/jwks/client_fixture" && local.service_env.console.JARVIS_ENV == "production" && local.service_env.api.JARVIS_LISTEN == "0.0.0.0:8080"
    error_message = "Production signing keys, auth mode and reachable listener must be explicit."
  }
}
run "dr_requires_prior_promotion" {
  command = plan
  variables { active_region = "dr" }
  expect_failures = [google_cloud_run_v2_service.dr, google_cloud_run_v2_worker_pool.workers_dr]
}
run "project_apps_require_binding" {
  command = plan
  variables { include_project_apps = true }
  expect_failures = [google_cloud_run_v2_service.services, check.private_app_bindings]
}
run "mutable_images_rejected" {
  command = plan
  variables { images = { api = "registry.test/api:latest", worker = "registry.test/api:latest", console = "registry.test/console:latest", radar = "registry.test/radar:latest", fly_brain = "registry.test/fly:latest" } }
  expect_failures = [var.images]
}

run "failback_requires_reestablished_primary" {
  command = plan
  variables { dr_database_promoted = true }
  expect_failures = [google_cloud_run_v2_service.services, google_cloud_run_v2_worker_pool.workers]
}
run "tls_auth_and_secret_transport" {
  command = plan
  assert {
    condition     = google_redis_instance.limits.auth_enabled && google_redis_instance.dr.auth_enabled && google_sql_database_instance.primary.settings[0].ip_configuration[0].ssl_mode == "ENCRYPTED_ONLY" && google_sql_database_instance.dr.settings[0].ip_configuration[0].ssl_mode == "ENCRYPTED_ONLY" && google_sql_database_instance.primary.settings[0].ip_configuration[0].server_ca_mode == "GOOGLE_MANAGED_CAS_CA" && google_sql_database_instance.dr.settings[0].ip_configuration[0].server_ca_mode == "GOOGLE_MANAGED_CAS_CA"
    error_message = "SQL encryption and regional Redis AUTH are mandatory."
  }
  assert {
    condition     = contains(keys(local.service_secret_env.api), "REDIS_URL") && !contains(keys(local.service_env.api), "REDIS_URL")
    error_message = "Redis credentials must travel through secret references."
  }
}
run "jwks_userinfo_rejected" {
  command = plan
  variables { workos_jwks_url = "https://user:password@api.workos.com/keys" }
  expect_failures = [var.workos_jwks_url]
}

run "inactive_region_invocation_removed" {
  command = plan
  variables {
    active_region        = "dr"
    dr_database_promoted = true
  }
  assert {
    condition     = length(google_cloud_run_v2_service_iam_member.load_balancer_invoker) == 0 && length(google_cloud_run_v2_service_iam_member.dr_invoker) == 2
    error_message = "Only the active region may grant load balancer invocation. Old database fencing/draining still requires a real drill."
  }
}
