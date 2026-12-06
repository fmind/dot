#!/bin/sh
# Compile canonical reviewer supagents into global harness dirs after apply.
# A run_after_ stamp avoids run_onchange_ state poisoning when bare apply precedes
# installation, recompiles on supagents version upgrades, and self-heals deleted outputs.
set -eu
supagents_bin="${HOME}/.local/share/mise/shims/supagents"
source_dir="${CHEZMOI_SOURCE_DIR}/dot_agents/supagents"
config_file="${CHEZMOI_SOURCE_DIR}/supagents.yaml"
# Bare apply can precede installation; `mise run full` defers hooks until supagents is installed.
[ -x "${supagents_bin}" ] && [ -d "${source_dir}" ] && [ -f "${config_file}" ] || exit 0
export LC_ALL=C
fingerprint="supagents.yaml:$(cksum <"${config_file}")"
for file in "${source_dir}"/*.md; do
  [ -f "${file}" ] || continue
  file_sum="$(cksum <"${file}")"
  fingerprint="${fingerprint}
${file##*/}:${file_sum}"
done
sources_hash="$(printf '%s\n' "${fingerprint}" | cksum)"
version="$("${supagents_bin}" --version </dev/null)"
current="${sources_hash} ${version}"
cache_dir="${XDG_CACHE_HOME:-${HOME}/.cache}/fmind-dot"
stamp="${cache_dir}/supagents.stamp"
previous=""
[ -f "${stamp}" ] && previous="$(cat "${stamp}")"
outputs_present=1
for file in "${source_dir}"/*.md; do
  [ -f "${file}" ] || continue
  name="${file##*/}"
  case "${name}" in
  _*) continue ;;
  *) ;;
  esac
  stem="${name%.md}"
  if ! [ -f "${HOME}/.gemini/config/agents/${name}" ] ||
    ! [ -f "${HOME}/.copilot/agents/${stem}.agent.md" ] ||
    ! [ -f "${HOME}/.pi/agent/agents/${name}" ]; then
    outputs_present=0
  fi
done
if [ "${outputs_present}" -eq 1 ] && [ "${previous}" = "${current}" ]; then
  exit 0
fi
"${supagents_bin}" build --strict --global --source-dir "${source_dir}" --config "${config_file}" </dev/null
"${supagents_bin}" clean --global --no-input --source-dir "${source_dir}" --config "${config_file}" </dev/null
mkdir -p "${cache_dir}"
printf '%s\n' "${current}" >"${stamp}"
