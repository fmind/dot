#!/usr/bin/env bash
# agy updates itself; verify the pinned installer SHA-256 before running, and isolate
# HOME/XDG_* so `agy install` never appends duplicate PATH lines to managed shell profiles.
set -euo pipefail
if [ -x "${HOME}/.local/bin/agy" ] || command -v agy >/dev/null; then
  exit 0
fi
AGY_INSTALLER_SHA256="62966c07365423bd4dc209355060744058fb30d60f5323e2d360e39de64e5042"
real_home="${HOME}"
installer=""
scratch=""
cleanup() {
  if [ -n "${installer}" ]; then rm -f -- "${installer}"; fi
  if [ -n "${scratch}" ]; then rm -rf -- "${scratch}"; fi
}
trap cleanup EXIT
trap 'trap - EXIT; cleanup; trap - INT; kill -INT $$' INT
trap 'trap - EXIT; cleanup; trap - TERM; kill -TERM $$' TERM
installer="$(mktemp)"
scratch="$(mktemp -d)"
curl -fsSL --proto '=https' --tlsv1.2 --connect-timeout 15 --max-time 120 -o "${installer}" https://antigravity.google/cli/install.sh
if command -v sha256sum >/dev/null; then
  actual="$(sha256sum "${installer}" | awk '{print $1}')"
elif command -v shasum >/dev/null; then
  actual="$(shasum -a 256 "${installer}" | awk '{print $1}')"
else
  printf 'Missing sha256sum/shasum to verify Antigravity CLI installer\n' >&2
  exit 1
fi
if [ "${actual}" != "${AGY_INSTALLER_SHA256}" ]; then
  printf 'Antigravity CLI installer checksum mismatch: expected %s, got %s; update the pin or install manually\n' "${AGY_INSTALLER_SHA256}" "${actual}" >&2
  exit 1
fi
HOME="${scratch}" \
  XDG_CONFIG_HOME="${scratch}/.config" \
  XDG_DATA_HOME="${scratch}/.local/share" \
  XDG_CACHE_HOME="${scratch}/.cache" \
  bash "${installer}" --dir "${real_home}/.local/bin"
