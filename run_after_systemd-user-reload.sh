#!/bin/sh
# Docs: https://www.freedesktop.org/software/systemd/man/latest/systemctl.html#daemon-reload
# Reload systemd user units after apply when unit files change.
# A run_after_ stamp avoids run_onchange_ state poisoning when bare apply precedes
# installation or runs without a user manager.
set -eu
command -v systemctl >/dev/null 2>&1 || exit 0
# No user manager (containers, CI, SSH without lingering): the next login loads the drop-ins
# and starts the nightly update check through its managed timers.target.wants link.
systemctl --user show-environment >/dev/null 2>&1 || exit 0

export LC_ALL=C
unit_dir="${HOME}/.config/systemd/user"
fingerprint=""
for rel in \
  antigravity-cli-daemon.service.d/path.conf \
  antigravity-cli-daemon-update.timer \
  antigravity-cli-daemon-update.service; do
  unit="${unit_dir}/${rel}"
  if [ -f "${unit}" ]; then
    unit_sum="$(cksum <"${unit}")"
    fingerprint="${fingerprint}${rel}:${unit_sum}
"
  fi
done

current="$(printf '%s\n' "${fingerprint}" | cksum)"
cache_dir="${XDG_CACHE_HOME:-${HOME}/.cache}/fmind-dot"
stamp="${cache_dir}/systemd-user.stamp"
previous=""
[ -f "${stamp}" ] && previous="$(cat "${stamp}")"
if [ "${previous}" = "${current}" ]; then
  exit 0
fi

systemctl --user daemon-reload 2>/dev/null || exit 0
# Stop retired agentsview units once after .chezmoiremove removes their unit files.
systemctl --user stop agentsview.service agentsview-audit.timer 2>/dev/null || true
rc=0
systemctl --user start antigravity-cli-daemon-update.timer || rc=1
# Never restart from apply: the agy daemon hosts remote-control sessions, possibly this one.
if systemctl --user is-active --quiet antigravity-cli-daemon.service; then
  echo "systemd units reloaded; if the agy daemon drop-in changed, restart it: systemctl --user restart antigravity-cli-daemon.service"
fi
if [ "${rc}" -eq 0 ]; then
  mkdir -p "${cache_dir}"
  printf '%s\n' "${current}" >"${stamp}"
fi
exit "${rc}"
