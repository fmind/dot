#!/bin/sh
# Unload retired macOS LaunchAgents once after .chezmoiremove removes their plists.
set -eu
command -v launchctl >/dev/null 2>&1 || exit 0
domain="gui/$(id -u)"
launchctl print "${domain}" >/dev/null 2>&1 || exit 0
for label in dev.fmind.agentsview dev.fmind.agentsview-audit; do
  if [ ! -f "${HOME}/Library/LaunchAgents/${label}.plist" ] && launchctl print "${domain}/${label}" >/dev/null 2>&1; then
    launchctl bootout "${domain}/${label}" 2>/dev/null || true
  fi
done
