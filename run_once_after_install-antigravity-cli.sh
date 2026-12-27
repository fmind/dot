#!/usr/bin/env bash
# agy updates itself via an unversioned installer; stage over TLS 1.2 and isolate
# HOME/XDG_* so `agy install` never appends duplicate PATH lines to managed shell profiles.
set -euo pipefail
if [ -x "${HOME}/.local/bin/agy" ] || command -v agy >/dev/null; then
  exit 0
fi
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
curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 --retry-delay 2 --connect-timeout 15 --max-time 120 -o "${installer}" https://antigravity.google/cli/install.sh
env -u ZDOTDIR -u XDG_BIN_HOME \
  HOME="${scratch}" \
  XDG_CONFIG_HOME="${scratch}/.config" \
  XDG_DATA_HOME="${scratch}/.local/share" \
  XDG_STATE_HOME="${scratch}/.local/state" \
  XDG_CACHE_HOME="${scratch}/.cache" \
  bash "${installer}" --dir "${real_home}/.local/bin"
