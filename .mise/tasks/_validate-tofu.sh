#!/usr/bin/env bash
#MISE description="Stage and validate OpenTofu template directories with the canonical lockfile"
#MISE hide=true
set -euo pipefail

lock_file="skills/infra/references/opentofu/templates/.terraform.lock.hcl"
template_dirs=(
  "skills/infra/references/opentofu/templates"
  "skills/gcloud/references/observability-sre/templates"
  "skills/gcloud/references/data-resilience/templates"
  "skills/gcloud/references/networking-edge/templates"
)

tmp="$(mktemp -d)"
trap 'rm -rf "${tmp}"' EXIT INT TERM

cache_dir="${TF_PLUGIN_CACHE_DIR:-}"
if [ -z "${cache_dir}" ] && [ -d "${HOME}/.terraform.d/plugin-cache" ]; then
  cache_dir="${HOME}/.terraform.d/plugin-cache"
fi
if [ -z "${cache_dir}" ]; then
  cache_dir="${tmp}/plugin-cache"
  mkdir -p "${cache_dir}"
fi

export TF_PLUGIN_CACHE_DIR="${cache_dir}"
export TF_IN_AUTOMATION=1

idx=0
for rel in "${template_dirs[@]}"; do
  stage="${tmp}/t${idx}"
  idx=$((idx + 1))
  mkdir -p "${stage}"
  cp "${lock_file}" "${stage}/.terraform.lock.hcl"

  has_versions=0
  has_tests=0
  for src in "${rel}"/*.tf "${rel}"/*.tftest.hcl; do
    [ -f "${src}" ] || continue
    base="$(basename "${src}")"
    case "${base}" in
    *.tftest.hcl)
      mkdir -p "${stage}/tests"
      cp "${src}" "${stage}/tests/${base}"
      has_tests=1
      ;;
    versions.tf | providers.tf)
      cp "${src}" "${stage}/${base}"
      has_versions=1
      ;;
    *)
      cp "${src}" "${stage}/${base}"
      ;;
    esac
  done

  if [ "${has_versions}" -eq 0 ]; then
    cat >"${stage}/providers.tf" <<'EOF'
terraform {
  required_providers {
    google = {
      source  = "hashicorp/google"
      version = "~> 8.0"
    }
  }
}
EOF
  fi

  tofu "-chdir=${stage}" init -backend=false -input=false -lockfile=readonly -no-color
  tofu "-chdir=${stage}" validate -no-color
  if [ "${has_tests}" -eq 1 ]; then
    tofu "-chdir=${stage}" test -no-color
  fi
done
