#!/usr/bin/env bash
set -euo pipefail

export PATH="${HOME}/.local/bin:${HOME}/.local/share/mise/shims${PATH:+:${PATH}}"
SOURCE_DIR="${HOME}/.local/share/chezmoi"
DOT_REPO_URL="${DOT_REPO_URL:-https://github.com/fmind/dot.git}"
# The mise release installed when mise is absent. mise.toml's min_version rejects
# an older existing installation. The versioned installer embeds static SHA-256
# checksums for every platform release archive when MISE_VERSION matches it.
MINIMUM_MISE_VERSION="2026.12.12"
MISE_INSTALLER_SHA256="90df4f5381bab3253734e4839429e021e0b581df9facb9225aab117e80c3ce0c"

verify_sha256() {
  local file="$1" expected="$2" actual=""
  if command -v sha256sum >/dev/null; then
    actual="$(sha256sum -- "${file}" | awk '{print $1}')"
  elif command -v shasum >/dev/null; then
    actual="$(shasum -a 256 -- "${file}" | awk '{print $1}')"
  else
    printf 'Missing sha256sum/shasum to verify mise download\n' >&2
    return 1
  fi
  if [ "${actual}" != "${expected}" ]; then
    printf 'mise installer checksum mismatch: expected %s, got %s\n' "${expected}" "${actual}" >&2
    return 1
  fi
}

mise_installer=""
cleanup_mise() {
  if [ -n "${mise_installer}" ]; then rm -f -- "${mise_installer}"; fi
}

install_mise() {
  echo "=> Installing mise ${MINIMUM_MISE_VERSION}..."
  trap cleanup_mise EXIT
  trap 'trap - EXIT; cleanup_mise || true; trap - INT; kill -s INT $$' INT
  trap 'trap - EXIT; cleanup_mise || true; trap - TERM; kill -s TERM $$' TERM
  mise_installer="$(mktemp)"
  curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 --retry-delay 2 --connect-timeout 15 --max-time 120 \
    -o "${mise_installer}" \
    "https://github.com/jdx/mise/releases/download/v${MINIMUM_MISE_VERSION}/install.sh"
  verify_sha256 "${mise_installer}" "${MISE_INSTALLER_SHA256}"
  MISE_VERSION="v${MINIMUM_MISE_VERSION}" \
    MISE_INSTALL_PATH="${HOME}/.local/bin/mise" \
    sh "${mise_installer}" </dev/null
  cleanup_mise
  mise_installer=""
  trap - EXIT INT TERM
}

command -v mise >/dev/null || install_mise

if [ ! -d "${SOURCE_DIR}" ]; then
  echo "=> Cloning dot repository..."
  git clone -- "${DOT_REPO_URL}" "${SOURCE_DIR}"
else
  echo "=> Updating dot repository..."
  if [ "${SKIP_GIT_PULL:-}" = "true" ]; then
    echo "=> Skipping git pull as requested by environment variable."
  else
    git -C "${SOURCE_DIR}" pull --ff-only
  fi
fi

# Ignore any pre-existing global mise config so bootstrap uses only this repo's locked version.
repo_mise() {
  env -u MISE_GLOBAL_CONFIG_FILE -u MISE_SYSTEM_CONFIG_FILE \
    MISE_IGNORED_CONFIG_PATHS="${MISE_CONFIG_DIR:-${XDG_CONFIG_HOME:-${HOME}/.config}/mise}" \
    mise -C "${SOURCE_DIR}" "$@"
}

# All repository tasks are owned by this config, including calls from dot/.
echo "=> Trusting mise config..."
repo_mise trust -y "${SOURCE_DIR}/mise.toml"

# Initialize chezmoi using the repository-locked release when chezmoi is absent.

echo "=> Initializing dot..."
if command -v chezmoi >/dev/null; then
  chezmoi_bin="chezmoi"
else
  echo "=> Installing locked chezmoi..."
  repo_mise --locked install -y chezmoi
  chezmoi_bin="$(
    set -e
    repo_mise which chezmoi
  )"
fi
"${chezmoi_bin}" init --force --source "${SOURCE_DIR}" "$@"

# Complete the ordered bootstrap: full (install, apply, deploy), hooks, and editor.
echo "=> Completing environment bootstrap..."
repo_mise run install

echo "=> Install complete! You are ready to go."
