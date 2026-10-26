output "primary_sql_connection" {
  value = google_sql_database_instance.primary.connection_name
}
output "dr_sql_connection" {
  value = google_sql_database_instance.dr.connection_name
}
output "redis_host" {
  value     = google_redis_instance.limits.host
  sensitive = true
}
output "runtime_service_accounts" {
  value = {
    api       = google_service_account.api.email,
    worker    = google_service_account.worker.email,
    migration = google_service_account.migration.email,
    backup    = google_service_account.backup.email
  }
}
output "cloud_run_services" {
  value = {
    for k, v in google_cloud_run_v2_service.services : k => v.uri
  }
}
