resource "google_compute_region_network_endpoint_group" "serverless" {
  for_each              = local.enabled_services
  name                  = "${local.prefix}-${each.key}-neg"
  region                = var.primary_region
  network_endpoint_type = "SERVERLESS"
  cloud_run {
    service = google_cloud_run_v2_service.services[each.key].name
  }
}
resource "google_compute_backend_service" "services" {
  for_each              = local.enabled_services
  name                  = "${local.prefix}-${each.key}"
  protocol              = "HTTPS"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  security_policy       = google_compute_security_policy.edge.id
  backend {
    group = var.active_region == "primary" ? google_compute_region_network_endpoint_group.serverless[each.key].id : google_compute_region_network_endpoint_group.serverless_dr[each.key].id
  }
  log_config {
    enable      = true
    sample_rate = 1
  }
}
resource "google_cloud_run_v2_service_iam_member" "load_balancer_invoker" {
  for_each = var.active_region == "primary" ? google_cloud_run_v2_service.services : {}
  name     = each.value.name
  location = each.value.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}
resource "google_compute_managed_ssl_certificate" "main" {
  name = local.prefix
  managed {
    domains = [for service in values(local.enabled_services) : service.host]
  }
}
resource "google_compute_url_map" "https" {
  name            = local.prefix
  default_service = google_compute_backend_service.services["console"].id
  dynamic "host_rule" {
    for_each = local.enabled_services
    content {
      hosts        = [host_rule.value.host]
      path_matcher = host_rule.key
    }
  }
  dynamic "path_matcher" {
    for_each = local.enabled_services
    content {
      name            = path_matcher.key
      default_service = google_compute_backend_service.services[path_matcher.key].id
    }
  }
}
resource "google_compute_target_https_proxy" "main" {
  name             = local.prefix
  url_map          = google_compute_url_map.https.id
  ssl_certificates = [google_compute_managed_ssl_certificate.main.id]
}
resource "google_compute_global_address" "edge" {
  name = "${local.prefix}-edge"
}
resource "google_compute_global_forwarding_rule" "https" {
  name                  = "${local.prefix}-https"
  ip_address            = google_compute_global_address.edge.id
  port_range            = "443"
  target                = google_compute_target_https_proxy.main.id
  load_balancing_scheme = "EXTERNAL_MANAGED"
}
resource "google_compute_url_map" "http_redirect" {
  name = "${local.prefix}-http-redirect"
  default_url_redirect {
    https_redirect         = true
    strip_query            = false
    redirect_response_code = "MOVED_PERMANENTLY_DEFAULT"
  }
}
resource "google_compute_target_http_proxy" "redirect" {
  name    = "${local.prefix}-http-redirect"
  url_map = google_compute_url_map.http_redirect.id
}
resource "google_compute_global_forwarding_rule" "http" {
  name                  = "${local.prefix}-http"
  ip_address            = google_compute_global_address.edge.id
  port_range            = "80"
  target                = google_compute_target_http_proxy.redirect.id
  load_balancing_scheme = "EXTERNAL_MANAGED"
}
output "load_balancer_ip" {
  value = google_compute_global_address.edge.address
}
resource "google_cloud_run_v2_service_iam_member" "dr_invoker" {
  for_each = var.active_region == "dr" ? google_cloud_run_v2_service.dr : {}
  name     = each.value.name
  location = each.value.location
  role     = "roles/run.invoker"
  member   = "allUsers"
}
resource "google_compute_region_network_endpoint_group" "serverless_dr" {
  for_each              = local.enabled_services
  name                  = "${local.prefix}-${each.key}-dr-neg"
  region                = var.dr_region
  network_endpoint_type = "SERVERLESS"
  cloud_run {
    service = google_cloud_run_v2_service.dr[each.key].name
  }
}
