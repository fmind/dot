#!/bin/sh
# Docs: https://developer.apple.com/library/archive/documentation/MacOSX/Conceptual/BPSystemStartup/Chapters/CreatingLaunchdJobs.html
# Reload macOS LaunchAgents after apply when plists or the agentsview binary change.
# A run_after_ stamp avoids run_onchange_ state poisoning when bare apply precedes
# installation or runs over headless SSH, and restarts agentsview after upgrades.
set -eu
command -v launchctl >/dev/null 2>&1 || exit 0
av="${HOME}/.local/share/mise/installs/github-kenn-io-agentsview/latest/agentsview"
[ -x "${av}" ] || exit 0
domain="gui/$(id -u)"
# No GUI session (headless SSH or CI): the next login loads ~/Library/LaunchAgents automatically.
launchctl print "${domain}" >/dev/null 2>&1 || exit 0

export LC_ALL=C
fingerprint=""
loaded=1
for label in dev.fmind.agentsview dev.fmind.agentsview-audit; do
  plist="${HOME}/Library/LaunchAgents/${label}.plist"
  [ -f "${plist}" ] || continue
  plist_sum="$(cksum <"${plist}")"
  fingerprint="${fingerprint}${label}:${plist_sum}
"
  if ! launchctl print "${domain}/${label}" >/dev/null 2>&1; then
    loaded=0
  fi
done
[ -n "${fingerprint}" ] || exit 0

av_target="$(readlink "${av%/*}" 2>/dev/null || printf direct)"
av_version="$("${av}" --version </dev/null 2>&1 || printf unknown)"
current="$(printf '%s%s:%s\n' "${fingerprint}" "${av_target}" "${av_version}" | cksum)"
cache_dir="${XDG_CACHE_HOME:-${HOME}/.cache}/fmind-dot"
stamp="${cache_dir}/launchd-agents.stamp"
previous=""
[ -f "${stamp}" ] && previous="$(cat "${stamp}")"
if [ "${loaded}" -eq 1 ] && [ "${previous}" = "${current}" ]; then
  exit 0
fi

mkdir -p "${HOME}/Library/Logs"
for label in dev.fmind.agentsview dev.fmind.agentsview-audit; do
  plist="${HOME}/Library/LaunchAgents/${label}.plist"
  [ -f "${plist}" ] || continue
  launchctl bootout "${domain}/${label}" 2>/dev/null || true
done

# Cap and tighten logs after bootout (while stopped) and pre-create 0600 logs before bootstrap.
audit_helper="${HOME}/.local/libexec/agentsview-audit"
if [ -x "${audit_helper}" ]; then
  "${audit_helper}" --cap-logs --create || true
fi

rc=0
for label in dev.fmind.agentsview dev.fmind.agentsview-audit; do
  plist="${HOME}/Library/LaunchAgents/${label}.plist"
  [ -f "${plist}" ] || continue
  if ! launchctl bootstrap "${domain}" "${plist}" 2>/dev/null; then
    sleep 1
    launchctl bootstrap "${domain}" "${plist}" || rc=1
  fi
done

if [ "${rc}" -eq 0 ]; then
  mkdir -p "${cache_dir}"
  printf '%s\n' "${current}" >"${stamp}"
fi
exit "${rc}"
