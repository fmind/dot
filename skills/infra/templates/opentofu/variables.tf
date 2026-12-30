# Docs: https://opentofu.org/docs/language/values/variables/
variable "project" {
  description = "GCP project ID that owns every resource in this configuration"
  type        = string
}

variable "region" {
  description = "Default GCP region for regional resources"
  type        = string

  validation {
    condition     = can(regex("^[a-z]+-[a-z]+[0-9]+$", var.region))
    error_message = "Region must match the GCP region shape (for example europe-west1)."
  }
}

variable "labels" {
  description = "Common labels stamped on every resource for cost attribution"
  type        = map(string)
  default     = {}
}
