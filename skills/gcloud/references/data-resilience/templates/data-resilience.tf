# Docs: https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/sql_database_instance
# Production baseline for Cloud SQL (PostgreSQL) HA/backups/PITR, GCS backup
# buckets, regional Secret Manager replication, and Pub/Sub push with DLQ.

variable "project" {
  description = "GCP project ID"
  type        = string
}

variable "region" {
  description = "Primary GCP region (pin EU regions for GDPR residency)"
  type        = string
}

variable "slug" {
  description = "Service or workload slug"
  type        = string
}

variable "vpc_network_id" {
  description = "Self-link or ID of the private VPC network for Cloud SQL"
  type        = string
}

variable "push_endpoint" {
  description = "Private Cloud Run HTTPS URL receiving Pub/Sub push deliveries"
  type        = string
}

variable "push_invoker_sa_email" {
  description = "Service account email holding roles/run.invoker for Pub/Sub OIDC push"
  type        = string
}

variable "labels" {
  description = "Common labels for cost attribution"
  type        = map(string)
  default     = {}
}

data "google_project" "current" {
  project_id = var.project
}

resource "google_sql_database_instance" "primary" {
  project = var.project
  name    = "${var.slug}-pg"
  region  = var.region
  # Align with local compose.yaml (pgvector PG18) or upgrade together when deploying pgvector.
  database_version    = "POSTGRES_17"
  deletion_protection = true

  lifecycle {
    prevent_destroy = true
    ignore_changes  = [settings[0].disk_size]
  }

  settings {
    tier                  = "db-custom-1-3840"
    availability_type     = "REGIONAL"
    disk_autoresize       = true
    disk_autoresize_limit = 100
    disk_size             = 20
    user_labels           = var.labels

    ip_configuration {
      ipv4_enabled    = false
      private_network = var.vpc_network_id
      ssl_mode        = "ENCRYPTED_ONLY"
    }

    backup_configuration {
      enabled                        = true
      point_in_time_recovery_enabled = true
      start_time                     = "02:00"
      transaction_log_retention_days = 7

      backup_retention_settings {
        retained_backups = 14
        retention_unit   = "COUNT"
      }
    }

    maintenance_window {
      day          = 7
      hour         = 3
      update_track = "stable"
    }

    database_flags {
      name  = "cloudsql.iam_authentication"
      value = "on"
    }
    database_flags {
      name  = "log_checkpoints"
      value = "on"
    }
    database_flags {
      name  = "log_connections"
      value = "on"
    }
    database_flags {
      name  = "log_disconnections"
      value = "on"
    }
    database_flags {
      name  = "log_lock_waits"
      value = "on"
    }
    database_flags {
      name  = "log_min_duration_statement"
      value = "-1"
    }
    database_flags {
      name  = "log_min_messages"
      value = "warning"
    }
    database_flags {
      name  = "log_statement"
      value = "ddl"
    }
    database_flags {
      name  = "log_temp_files"
      value = "0"
    }
  }
}

resource "google_storage_bucket" "backups" {
  project                     = var.project
  name                        = "${var.project}-${var.slug}-backups"
  location                    = var.region
  labels                      = var.labels
  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  versioning {
    enabled = true
  }

  soft_delete_policy {
    retention_duration_seconds = 604800
  }

  lifecycle_rule {
    condition {
      num_newer_versions         = 10
      days_since_noncurrent_time = 90
    }
    action {
      type = "Delete"
    }
  }
}

resource "google_secret_manager_secret" "app_secret" {
  project   = var.project
  secret_id = "${var.slug}-app-secret"
  labels    = var.labels

  replication {
    user_managed {
      replicas {
        location = var.region
      }
    }
  }
}

resource "google_pubsub_topic" "events" {
  project = var.project
  name    = "${var.slug}-events"
  labels  = var.labels
}

resource "google_pubsub_topic" "events_dlq" {
  project = var.project
  name    = "${var.slug}-events-dlq"
  labels  = var.labels
}

# Retain dead-letter messages for triage and replay instead of dropping unsubscribed deliveries.
resource "google_pubsub_subscription" "events_dlq_pull" {
  project                    = var.project
  name                       = "${var.slug}-events-dlq-pull"
  topic                      = google_pubsub_topic.events_dlq.name
  message_retention_duration = "604800s"
  labels                     = var.labels
}

resource "google_pubsub_topic_iam_member" "events_dlq_publisher" {
  project = var.project
  topic   = google_pubsub_topic.events_dlq.name
  role    = "roles/pubsub.publisher"
  member  = "serviceAccount:service-${data.google_project.current.number}@gcp-sa-pubsub.iam.gserviceaccount.com"
}

resource "google_pubsub_subscription" "events_push" {
  project              = var.project
  name                 = "${var.slug}-events-push"
  topic                = google_pubsub_topic.events.name
  ack_deadline_seconds = 30
  labels               = var.labels

  push_config {
    push_endpoint = var.push_endpoint
    oidc_token {
      service_account_email = var.push_invoker_sa_email
    }
  }

  retry_policy {
    minimum_backoff = "10s"
    maximum_backoff = "600s"
  }

  dead_letter_policy {
    dead_letter_topic     = google_pubsub_topic.events_dlq.id
    max_delivery_attempts = 5
  }
}

resource "google_pubsub_subscription_iam_member" "events_push_dlq_subscriber" {
  project      = var.project
  subscription = google_pubsub_subscription.events_push.name
  role         = "roles/pubsub.subscriber"
  member       = "serviceAccount:service-${data.google_project.current.number}@gcp-sa-pubsub.iam.gserviceaccount.com"
}
