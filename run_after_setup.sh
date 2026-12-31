#!/bin/sh
# Post-apply setup: trust repos, rebuild bat cache, compile supagents, reload systemd, and link skills.
set -eu

export PATH="${MISE_DATA_DIR:-${XDG_DATA_HOME:-${HOME}/.local/share}/mise}/shims${PATH:+:${PATH}}"

# Pre-accept harness folder trust for allowlisted repos and this checkout.
dot="${HOME}/.local/bin/dot"
if [ -x "${dot}" ] && [ ! -d "${dot}" ]; then
  "${dot}" trust all "${CHEZMOI_SOURCE_DIR}" >/dev/null
fi

# Rebuild bat's theme cache when bat and the managed theme are present.
if command -v bat >/dev/null 2>&1 && [ -f "${XDG_CONFIG_HOME:-${HOME}/.config}/bat/themes/fmind.tmTheme" ]; then
  bat cache --build >/dev/null
fi

# Compile global supagents and prune orphaned host outputs.
supagents_src="${CHEZMOI_SOURCE_DIR}/dot_agents/supagents"
if command -v supagents >/dev/null 2>&1 && [ -d "${supagents_src}" ]; then
  supagents build --strict --quiet --scope global --source-dir "${supagents_src}"
  supagents clean --quiet --scope global --no-input --source-dir "${supagents_src}"
fi

# Reload Linux systemd user units without restarting an active daemon.
os_name="$(uname -s)"
if [ "${os_name}" = "Linux" ] && command -v systemctl >/dev/null 2>&1 && systemctl --user show-environment >/dev/null 2>&1; then
  daemon_changed="$(systemctl --user show -p NeedDaemonReload --value antigravity-cli-daemon.service 2>/dev/null || true)"
  systemctl --user daemon-reload
  systemctl --user start antigravity-cli-daemon-update.timer
  if [ "${daemon_changed}" = "yes" ] && systemctl --user is-active --quiet antigravity-cli-daemon.service; then
    printf 'systemd units reloaded; restart the agy daemon to apply drop-in changes: systemctl --user restart antigravity-cli-daemon.service\n' >&2
  fi
fi

# Link global skills from skills/<name> into ~/.agents/skills/<name>.
skills_root="${CHEZMOI_SOURCE_DIR}/skills"
if [ -d "${skills_root}" ]; then
  agents_dir="${HOME}/.agents"
  catalog="${agents_dir}/skills"
  if [ -L "${agents_dir}" ] || [ -L "${catalog}" ] || { [ -e "${catalog}" ] && [ ! -d "${catalog}" ]; }; then
    printf 'setup: global skills catalog must be a real directory; resolve its owner before applying\n' >&2
    exit 1
  fi
  mkdir -p -- "${catalog}"

  for skill_md in "${skills_root}"/*/SKILL.md; do
    [ -f "${skill_md}" ] && [ ! -L "${skill_md}" ] || continue
    skill_dir="${skill_md%/SKILL.md}"
    name="${skill_dir##*/}"
    link="${catalog}/${name}"
    if [ -L "${link}" ]; then
      cur="$(readlink "${link}")"
      if [ "${cur}" != "${skill_dir}" ]; then
        printf 'setup: skill %s belongs to another source; resolve the name collision before applying\n' "${name}" >&2
        exit 1
      fi
    elif [ -e "${link}" ]; then
      printf 'setup: skill %s already exists; relocate the conflicting package before applying\n' "${name}" >&2
      exit 1
    else
      ln -s -- "${skill_dir}" "${link}"
    fi
  done

  for entry in "${catalog}"/*; do
    [ -L "${entry}" ] || continue
    name="${entry##*/}"
    cur="$(readlink "${entry}")"
    if [ "${cur}" = "${skills_root}/${name}" ] && [ ! -f "${skills_root}/${name}/SKILL.md" ]; then
      rm -f -- "${entry}"
    fi
  done
fi
