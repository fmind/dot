# Docs: https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/monitoring_alert_policy
# Production baseline for Cloud Monitoring SLOs, burn-rate alerts, Google Chat +
# Email + Pub/Sub notifications, log retention/exclusions, and Billing Budgets.

variable "project" {
  description = "GCP project ID"
  type        = string
}

variable "service_name" {
  description = "Cloud Run service name"
  type        = string
}

variable "service_host" {
  description = "Public HTTPS hostname probed by uptime checks"
  type        = string
}

variable "alert_email" {
  description = "Primary ops email for alert notifications"
  type        = string
}

variable "google_chat_space_id" {
  description = "Google Chat space ID in the form spaces/<id>"
  type        = string
}

variable "billing_account_id" {
  description = "Cloud Billing account ID"
  type        = string
}

variable "monthly_budget_units" {
  description = "Monthly project budget ceiling in whole currency units"
  type        = string
}

variable "budget_currency" {
  description = "ISO-4217 currency code for the billing budget"
  type        = string
  default     = "EUR"
}

variable "runbook_url" {
  description = "Runbook URL attached to alert notifications"
  type        = string
}

variable "enable_public_uptime_check" {
  description = "Enable external HTTPS uptime check and alert (keep false for private or IAP-fronted services)"
  type        = bool
  default     = false
}

variable "log_bucket_location" {
  description = "Location for the project-level _Default log bucket (e.g. global or regional EU like europe-west1)"
  type        = string
  default     = "global"
}

variable "labels" {
  description = "Common labels for cost attribution"
  type        = map(string)
  default     = {}
}

resource "google_monitoring_notification_channel" "email" {
  project      = var.project
  display_name = "${var.service_name} ops email"
  type         = "email"
  labels = {
    email_address = var.alert_email
  }
}

resource "google_monitoring_notification_channel" "google_chat" {
  project      = var.project
  display_name = "${var.service_name} Google Chat"
  type         = "google_chat"
  labels = {
    space = var.google_chat_space_id
  }
}

data "google_project" "current" {
  project_id = var.project
}

resource "google_pubsub_topic" "alerts" {
  project = var.project
  name    = "${var.service_name}-alerts"
  labels  = var.labels
}

# Retain alerts on a durable pull subscription until a dedicated consumer or adapter attaches.
resource "google_pubsub_subscription" "alerts_pull" {
  project                    = var.project
  name                       = "${var.service_name}-alerts-pull"
  topic                      = google_pubsub_topic.alerts.name
  message_retention_duration = "604800s"
  labels                     = var.labels
}

# Allow Cloud Monitoring notifications to publish to the alert topic.
# Cloud Billing budgets publish via Google's billing-budget-alert@system.gserviceaccount.com service account if you tighten IAM explicitly.
resource "google_pubsub_topic_iam_member" "alerts_monitoring_publisher" {
  project = var.project
  topic   = google_pubsub_topic.alerts.name
  role    = "roles/pubsub.publisher"
  member  = "serviceAccount:service-${data.google_project.current.number}@gcp-sa-monitoring-notification.iam.gserviceaccount.com"
}

resource "google_pubsub_topic_iam_member" "alerts_billing_publisher" {
  project = var.project
  topic   = google_pubsub_topic.alerts.name
  role    = "roles/pubsub.publisher"
  member  = "serviceAccount:billing-budget-alert@system.gserviceaccount.com"
}

resource "google_monitoring_notification_channel" "pubsub" {
  project      = var.project
  display_name = "${var.service_name} alert bus"
  type         = "pubsub"
  labels = {
    topic = google_pubsub_topic.alerts.id
  }
}

resource "google_monitoring_uptime_check_config" "service" {
  count        = var.enable_public_uptime_check ? 1 : 0
  project      = var.project
  display_name = "${var.service_name} HTTPS health"
  timeout      = "10s"
  period       = "60s"

  http_check {
    path         = "/health"
    port         = 443
    use_ssl      = true
    validate_ssl = true
  }

  monitored_resource {
    type = "uptime_url"
    labels = {
      project_id = var.project
      host       = var.service_host
    }
  }
}

resource "google_monitoring_alert_policy" "uptime" {
  count        = var.enable_public_uptime_check ? 1 : 0
  project      = var.project
  display_name = "${var.service_name} uptime check failed"
  combiner     = "OR"

  conditions {
    display_name = "Uptime check failing from multiple regions"
    condition_threshold {
      filter          = "metric.type=\"monitoring.googleapis.com/uptime_check/check_passed\" resource.type=\"uptime_url\" metric.label.\"check_id\"=\"${google_monitoring_uptime_check_config.service[0].uptime_check_id}\""
      duration        = "120s"
      comparison      = "COMPARISON_GT"
      threshold_value = 1

      aggregations {
        alignment_period     = "60s"
        per_series_aligner   = "ALIGN_NEXT_OLDER"
        cross_series_reducer = "REDUCE_COUNT_FALSE"
        group_by_fields      = ["resource.label.host"]
      }
    }
  }

  notification_channels = [
    google_monitoring_notification_channel.google_chat.name,
    google_monitoring_notification_channel.email.name,
    google_monitoring_notification_channel.pubsub.name,
  ]

  documentation {
    mime_type = "text/markdown"
    content   = "Uptime check failed. Follow runbook: ${var.runbook_url}"
  }

  alert_strategy {
    auto_close = "1800s"
  }
}

resource "google_monitoring_custom_service" "service" {
  project      = var.project
  service_id   = var.service_name
  display_name = var.service_name
}

resource "google_monitoring_slo" "availability" {
  project             = var.project
  service             = google_monitoring_custom_service.service.service_id
  slo_id              = "${var.service_name}-availability"
  display_name        = "${var.service_name} 99.9% availability"
  goal                = 0.999
  rolling_period_days = 30

  request_based_sli {
    good_total_ratio {
      good_service_filter  = "metric.type=\"run.googleapis.com/request_count\" resource.type=\"cloud_run_revision\" resource.label.\"service_name\"=\"${var.service_name}\" metric.label.\"response_code_class\"!=\"5xx\""
      total_service_filter = "metric.type=\"run.googleapis.com/request_count\" resource.type=\"cloud_run_revision\" resource.label.\"service_name\"=\"${var.service_name}\""
    }
  }
}

resource "google_monitoring_alert_policy" "slo_fast_burn" {
  project      = var.project
  display_name = "${var.service_name} SLO fast burn"
  combiner     = "AND"

  conditions {
    display_name = "Fast error-budget burn (1h)"
    condition_threshold {
      filter          = "select_slo_burn_rate(\"${google_monitoring_slo.availability.name}\", \"3600s\")"
      duration        = "0s"
      comparison      = "COMPARISON_GT"
      threshold_value = 14.4
    }
  }

  conditions {
    display_name = "Sustained error-budget burn (5m)"
    condition_threshold {
      filter          = "select_slo_burn_rate(\"${google_monitoring_slo.availability.name}\", \"300s\")"
      duration        = "0s"
      comparison      = "COMPARISON_GT"
      threshold_value = 14.4
    }
  }

  notification_channels = [
    google_monitoring_notification_channel.google_chat.name,
    google_monitoring_notification_channel.email.name,
    google_monitoring_notification_channel.pubsub.name,
  ]

  documentation {
    mime_type = "text/markdown"
    content   = "Follow runbook: ${var.runbook_url}"
  }

  alert_strategy {
    auto_close = "1800s"
  }
}

resource "google_logging_metric" "service_errors" {
  project = var.project
  name    = "${var.service_name}_errors"
  filter  = "resource.type=\"cloud_run_revision\" resource.labels.service_name=\"${var.service_name}\" severity>=ERROR"

  metric_descriptor {
    metric_kind = "DELTA"
    value_type  = "INT64"
    unit        = "1"
  }
}

resource "google_monitoring_alert_policy" "error_logs" {
  project      = var.project
  display_name = "${var.service_name} error log spike"
  combiner     = "OR"

  conditions {
    display_name = "ERROR logs > 5 in 5m"
    condition_threshold {
      filter          = "metric.type=\"logging.googleapis.com/user/${google_logging_metric.service_errors.name}\" resource.type=\"cloud_run_revision\""
      duration        = "60s"
      comparison      = "COMPARISON_GT"
      threshold_value = 5

      aggregations {
        alignment_period     = "300s"
        per_series_aligner   = "ALIGN_SUM"
        cross_series_reducer = "REDUCE_SUM"
      }
    }
  }

  notification_channels = [
    google_monitoring_notification_channel.google_chat.name,
    google_monitoring_notification_channel.email.name,
  ]

  documentation {
    mime_type = "text/markdown"
    content   = "Inspect Error Reporting and follow runbook: ${var.runbook_url}"
  }

  alert_strategy {
    auto_close = "1800s"
  }
}

# Project-level singleton: move to a shared project module when hosting multiple services.
resource "google_logging_project_bucket_config" "default" {
  project        = var.project
  location       = var.log_bucket_location
  bucket_id      = "_Default"
  retention_days = 30
}

resource "google_logging_project_exclusion" "health_probes" {
  project     = var.project
  name        = "${var.service_name}-health-probes"
  description = "Drop healthy /health and /ready HTTP probe logs to control ingestion cost"
  filter      = "resource.type=\"cloud_run_revision\" resource.labels.service_name=\"${var.service_name}\" httpRequest.status=200 httpRequest.requestMethod=~\"^(?:GET|HEAD)$\" httpRequest.requestUrl=~\"^https?://[^/?#]+/(?:health|ready)$\""
}

resource "google_billing_budget" "project" {
  billing_account = var.billing_account_id
  display_name    = "${var.service_name} monthly budget"

  budget_filter {
    projects = ["projects/${data.google_project.current.number}"]
  }

  amount {
    specified_amount {
      currency_code = var.budget_currency
      units         = var.monthly_budget_units
    }
  }

  threshold_rules {
    threshold_percent = 0.5
    spend_basis       = "CURRENT_SPEND"
  }
  threshold_rules {
    threshold_percent = 0.8
    spend_basis       = "CURRENT_SPEND"
  }
  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "CURRENT_SPEND"
  }
  threshold_rules {
    threshold_percent = 1.0
    spend_basis       = "FORECASTED_SPEND"
  }

  depends_on = [google_pubsub_topic_iam_member.alerts_billing_publisher]

  all_updates_rule {
    pubsub_topic = google_pubsub_topic.alerts.id
    # Cloud Billing Budgets supports email and Pub/Sub notification channels (not Google Chat directly).
    monitoring_notification_channels = [
      google_monitoring_notification_channel.email.name,
    ]
  }
}
