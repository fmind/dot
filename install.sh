#!/usr/bin/env bash
set -euo pipefail

export PATH="${HOME}/.local/bin:${HOME}/.local/share/mise/shims:${PATH}"
SOURCE_DIR="${HOME}/.local/share/chezmoi"
DOT_REPO_URL="${DOT_REPO_URL:-https://github.com/fmind/dot.git}"
# The mise release installed when mise is absent. mise.toml's min_version rejects
# an older existing installation.
MINIMUM_MISE_VERSION="2026.12.12"

verify_sha256() {
  local file="$1" expected="$2" actual=""
  if command -v sha256sum >/dev/null; then
    actual="$(sha256sum "${file}" | awk '{print $1}')"
  elif command -v shasum >/dev/null; then
    actual="$(shasum -a 256 "${file}" | awk '{print $1}')"
  else
    printf 'Missing sha256sum/shasum to verify mise download\n' >&2
    return 1
  fi
  if [ "${actual}" != "${expected}" ]; then
    printf 'mise archive checksum mismatch: expected %s, got %s\n' "${expected}" "${actual}" >&2
    return 1
  fi
}

command -v mise >/dev/null || {
  echo "=> Installing mise ${MINIMUM_MISE_VERSION}..."
  mise_os="$(uname -s)"
  mise_arch="$(uname -m)"
  case "${mise_os}:${mise_arch}" in
  Linux:x86_64)
    mise_platform="linux-x64"
    mise_sha256="e589421648b4b5eaa805c4695141834577e6f71b353e8187711eb47257789fc2"
    ;;
  Linux:aarch64 | Linux:arm64)
    mise_platform="linux-arm64"
    mise_sha256="f01a98231de5a95604a3efd42b44151abef0017308a4da1caa513ed7551389dd"
    ;;
  Darwin:arm64)
    mise_platform="macos-arm64"
    mise_sha256="18c6c6064fad8fb9c5c76f9c03f76c78e57aecbfd35d58cf1115bc5b69177188"
    ;;
  *)
    printf 'Unsupported platform for mise bootstrap: %s %s\n' "${mise_os}" "${mise_arch}" >&2
    exit 1
    ;;
  esac
  mise_tmp=""
  mise_stage=""
  cleanup_mise() {
    if [ -n "${mise_tmp}" ]; then rm -rf -- "${mise_tmp}"; fi
    if [ -n "${mise_stage}" ]; then rm -f -- "${mise_stage}"; fi
  }
  trap cleanup_mise EXIT
  trap 'trap - EXIT; cleanup_mise; trap - INT; kill -INT $$' INT
  trap 'trap - EXIT; cleanup_mise; trap - TERM; kill -TERM $$' TERM
  mise_tmp="$(mktemp -d)"
  mise_archive="${mise_tmp}/mise.tar.gz"
  curl -fsSL --proto '=https' --tlsv1.2 --connect-timeout 15 --max-time 120 \
    -o "${mise_archive}" \
    "https://github.com/jdx/mise/releases/download/v${MINIMUM_MISE_VERSION}/mise-v${MINIMUM_MISE_VERSION}-${mise_platform}.tar.gz"
  verify_sha256 "${mise_archive}" "${mise_sha256}"
  tar -xzf "${mise_archive}" -C "${mise_tmp}" mise/bin/mise
  mkdir -p "${HOME}/.local/bin"
  mise_stage="$(mktemp "${HOME}/.local/bin/.mise.XXXXXX")"
  cp -- "${mise_tmp}/mise/bin/mise" "${mise_stage}"
  chmod 0755 "${mise_stage}"
  mv -f -- "${mise_stage}" "${HOME}/.local/bin/mise"
  mise_stage=""
}

if [ ! -d "${SOURCE_DIR}" ]; then
  echo "=> Cloning dot repository..."
  git clone "${DOT_REPO_URL}" "${SOURCE_DIR}"
else
  echo "=> Updating dot repository..."
  if [ "${SKIP_GIT_PULL:-}" = "true" ]; then
    echo "=> Skipping git pull as requested by environment variable."
  else
    git -C "${SOURCE_DIR}" pull --ff-only
  fi
fi

# All repository tasks are owned by this config, including calls from dot/.
echo "=> Trusting mise config..."
mise trust -y "${SOURCE_DIR}/mise.toml"

# Initialize chezmoi using the repository-locked release when chezmoi is absent.
# Ignore any pre-existing global mise config so bootstrap uses only this repo's locked version.
repo_mise() {
  MISE_IGNORED_CONFIG_PATHS="${MISE_CONFIG_DIR:-${XDG_CONFIG_HOME:-${HOME}/.config}/mise}" \
    mise -C "${SOURCE_DIR}" "$@"
}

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
mise -C "${SOURCE_DIR}" run install

echo "=> Install complete! You are ready to go."
