# Docs: https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/compute_security_policy
# Global External Application Load Balancer fronting a Cloud Run service with
# managed TLS, HTTP->HTTPS redirect, Cloud Armor WAF, rate limiting, and optional IAP.
# When ingress is internal-and-cloud-load-balancing (blocking direct *.run.app access),
# either enable IAP (granting roles/iap.httpsResourceAccessor on the backend service)
# or, for intentionally public apps, grant roles/run.invoker to allUsers behind Cloud Armor.

variable "project" {
  description = "GCP project ID"
  type        = string
}

variable "region" {
  description = "Region hosting the Cloud Run service"
  type        = string
}

variable "slug" {
  description = "Workload slug used for resource naming"
  type        = string
}

variable "domain" {
  description = "Public FQDN terminating on the managed TLS certificate"
  type        = string
}

variable "cloud_run_service_name" {
  description = "Target Cloud Run service name (set ingress to internal-and-cloud-load-balancing)"
  type        = string
}

variable "enable_iap" {
  description = "Enable Identity-Aware Proxy on the backend service for internal browser apps"
  type        = bool
  default     = false
}

resource "google_compute_global_address" "lb" {
  project = var.project
  name    = "${var.slug}-lb-ip"
}

resource "google_compute_region_network_endpoint_group" "run" {
  project               = var.project
  name                  = "${var.slug}-run-neg"
  region                = var.region
  network_endpoint_type = "SERVERLESS"

  cloud_run {
    service = var.cloud_run_service_name
  }
}

resource "google_compute_security_policy" "armor" {
  project = var.project
  name    = "${var.slug}-armor"

  rule {
    action   = "allow"
    priority = 2147483647
    match {
      versioned_expr = "SRC_IPS_V1"
      config {
        src_ip_ranges = ["*"]
      }
    }
    description = "Default allow rule"
  }

  rule {
    action   = "deny(403)"
    priority = 1000
    match {
      expr {
        expression = "evaluatePreconfiguredWaf('sqli-v33-stable', {'sensitivity': 1})"
      }
    }
    description = "Block SQL injection signatures"
  }

  rule {
    action   = "deny(403)"
    priority = 1010
    match {
      expr {
        expression = "evaluatePreconfiguredWaf('xss-v33-stable', {'sensitivity': 1})"
      }
    }
    description = "Block XSS signatures"
  }

  rule {
    action   = "throttle"
    priority = 2000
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
        count        = 120
        interval_sec = 60
      }
    }
    description = "Per-IP rate limit"
  }
}

resource "google_compute_backend_service" "run" {
  project               = var.project
  name                  = "${var.slug}-backend"
  protocol              = "HTTPS"
  load_balancing_scheme = "EXTERNAL_MANAGED"
  security_policy       = google_compute_security_policy.armor.id

  backend {
    group = google_compute_region_network_endpoint_group.run.id
  }

  iap {
    enabled = var.enable_iap
  }

  log_config {
    enable      = true
    sample_rate = 1.0
  }
}

resource "google_compute_managed_ssl_certificate" "cert" {
  project = var.project
  name    = "${var.slug}-cert"

  managed {
    domains = [var.domain]
  }
}

resource "google_compute_ssl_policy" "modern" {
  project         = var.project
  name            = "${var.slug}-tls"
  profile         = "MODERN"
  min_tls_version = "TLS_1_2"
}

resource "google_compute_url_map" "https" {
  project         = var.project
  name            = "${var.slug}-https"
  default_service = google_compute_backend_service.run.id
}

resource "google_compute_target_https_proxy" "https" {
  project          = var.project
  name             = "${var.slug}-https-proxy"
  url_map          = google_compute_url_map.https.id
  ssl_certificates = [google_compute_managed_ssl_certificate.cert.id]
  ssl_policy       = google_compute_ssl_policy.modern.id
}

resource "google_compute_global_forwarding_rule" "https" {
  project               = var.project
  name                  = "${var.slug}-https-fr"
  ip_address            = google_compute_global_address.lb.address
  port_range            = "443"
  target                = google_compute_target_https_proxy.https.id
  load_balancing_scheme = "EXTERNAL_MANAGED"
}

resource "google_compute_url_map" "http_redirect" {
  project = var.project
  name    = "${var.slug}-http-redirect"

  default_url_redirect {
    https_redirect         = true
    redirect_response_code = "MOVED_PERMANENTLY_DEFAULT"
    strip_query            = false
  }
}

resource "google_compute_target_http_proxy" "http" {
  project = var.project
  name    = "${var.slug}-http-proxy"
  url_map = google_compute_url_map.http_redirect.id
}

resource "google_compute_global_forwarding_rule" "http" {
  project               = var.project
  name                  = "${var.slug}-http-fr"
  ip_address            = google_compute_global_address.lb.address
  port_range            = "80"
  target                = google_compute_target_http_proxy.http.id
  load_balancing_scheme = "EXTERNAL_MANAGED"
}
