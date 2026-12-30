#!/usr/bin/env bash
# agy updates itself via an unversioned installer. Stage over TLS 1.2 and isolate
# HOME/XDG_* so `agy install` never appends duplicate PATH lines to managed shell profiles.
set -euo pipefail
if [ -x "${HOME}/.local/bin/agy" ] || command -v agy >/dev/null; then
  exit 0
fi
real_home="${HOME}"
tmp=""
cleanup() {
  if [ -n "${tmp}" ]; then rm -rf -- "${tmp}"; fi
}
trap cleanup EXIT
trap 'trap - EXIT; cleanup || true; trap - INT; kill -s INT $$' INT
trap 'trap - EXIT; cleanup || true; trap - TERM; kill -s TERM $$' TERM
tmp="$(mktemp -d)"
installer="${tmp}/install.sh"
scratch="${tmp}/home"
mkdir -p "${scratch}" "${real_home}/.local/bin"
curl -fsSL --proto '=https' --proto-redir '=https' --tlsv1.2 --retry 3 --retry-delay 2 --connect-timeout 15 --max-time 120 -o "${installer}" https://antigravity.google/cli/install.sh
env -u ZDOTDIR -u XDG_BIN_HOME \
  HOME="${scratch}" \
  XDG_CONFIG_HOME="${scratch}/.config" \
  XDG_DATA_HOME="${scratch}/.local/share" \
  XDG_STATE_HOME="${scratch}/.local/state" \
  XDG_CACHE_HOME="${scratch}/.cache" \
  bash "${installer}" --dir "${real_home}/.local/bin" </dev/null
