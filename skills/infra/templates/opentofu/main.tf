# Docs: https://registry.terraform.io/providers/hashicorp/google/latest/docs/resources/storage_bucket
provider "google" {
  project = var.project
  region  = var.region
}

# Minimal starter resource so `tofu validate`, `trivy config`, and `tofu test` pass offline.
resource "google_storage_bucket" "assets" {
  name     = "${var.project}-assets"
  location = var.region
  labels   = var.labels

  uniform_bucket_level_access = true
  public_access_prevention    = "enforced"

  logging {
    log_bucket = "${var.project}-access-logs"
  }

  versioning {
    enabled = true
  }

  lifecycle_rule {
    condition {
      num_newer_versions         = 5
      days_since_noncurrent_time = 30
    }
    action {
      type = "Delete"
    }
  }
}
