#!/usr/bin/env bash
#MISE description="Audit repo and source global mise locks for fixable advisories"
#MISE hide=true
set -euo pipefail

raw_tmp="$(mktemp -d)"
tmp="$(cd "${raw_tmp}" && pwd -P)"
trap 'rm -rf "${tmp}"' EXIT INT TERM

stage="${tmp}/.config/mise"
mkdir -p "${stage}"
cp dot_config/mise/config.toml dot_config/mise/mise.lock "${stage}/"
if [ -d dot_config/mise/exact_locks ]; then
  cp -R dot_config/mise/exact_locks "${stage}/locks"
fi

repo_root="$(pwd -P)"
env \
  -u MISE_IGNORED_CONFIG_PATHS \
  MISE_CONFIG_DIR="${stage}" \
  MISE_GLOBAL_CONFIG_FILE="${stage}/config.toml" \
  MISE_STATE_DIR="${tmp}/state-mise" \
  MISE_SYSTEM_CONFIG_DIR="${tmp}/system-mise" \
  MISE_SYSTEM_CONFIG_FILE="${tmp}/system-mise/config.toml" \
  MISE_TRUSTED_CONFIG_PATHS="${tmp}:${repo_root}" \
  MISE_LOCKED=1 \
  go -C dot run ./cmd/dot check mise --dir "${repo_root}" --global
