# Docs: https://opentofu.org/docs/language/settings/
terraform {
  required_version = ">= 1.10"

  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.0"
    }
  }

  # Remote state on GCS (uncomment after creating the bucket once):
  #   gcloud storage buckets create gs://<project>-tofu-state --project=<project> --location=<region> --uniform-bucket-level-access --public-access-prevention
  #   gcloud storage buckets update gs://<project>-tofu-state --project=<project> --versioning
  # backend "gcs" {
  #   bucket = "<project>-tofu-state"
  #   prefix = "<slug>"
  # }
}
