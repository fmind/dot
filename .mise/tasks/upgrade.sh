#!/usr/bin/env bash
#MISE description="Upgrade Go dependencies, mise tools, Actions, the theme pin, dprint plugins, and Neovim plugins, then verify before apply"
set -euo pipefail

if [ "${ALLOW_DIRTY:-0}" != "1" ]; then
  status="$(env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY -u GIT_ALTERNATE_OBJECT_DIRECTORIES git status --porcelain)"
  if [ -n "${status}" ]; then
    printf 'upgrade: working tree is dirty (commit/stash or pass ALLOW_DIRTY=1)\n' >&2
    exit 1
  fi
fi

global_cfg="${MISE_CONFIG_DIR:-${XDG_CONFIG_HOME:-${HOME}/.config}/mise}"
repo_mise() {
  env -u MISE_GLOBAL_CONFIG_FILE -u MISE_SYSTEM_CONFIG_FILE \
    MISE_IGNORED_CONFIG_PATHS="${global_cfg}" \
    mise "$@"
}

repo_mise lock --bump --yes
repo_mise --locked install -y
repo_mise exec -- go -C dot get -u ./...
repo_mise exec -- go -C dot get -modfile=tools/govulncheck.mod -u tool
repo_mise exec -- go -C dot mod tidy
repo_mise run _lock-global -- --bump
repo_mise run _pin-theme
repo_mise exec -- bash .mise/tasks/_audit-workflows.sh --update
repo_mise exec -- dprint config update --minimum-dependency-age P2D --yes
repo_mise run _sync-pins
repo_mise run all

# Apply only ~/.config/nvim with global mise config visible, update plugins/parsers, and capture lazy-lock.json.
chezmoi_bin="$(
  set -e
  repo_mise which chezmoi
)"
nvim_bin="$(
  set -e
  repo_mise which nvim
)"
nvim_dir="${HOME}/.config/nvim"
physical_root="$(pwd -P)"

env -u MISE_IGNORED_CONFIG_PATHS -u MISE_GLOBAL_CONFIG_FILE -u MISE_SYSTEM_CONFIG_FILE \
  "${chezmoi_bin}" apply --force "${nvim_dir}"
env -u MISE_IGNORED_CONFIG_PATHS -u MISE_GLOBAL_CONFIG_FILE -u MISE_SYSTEM_CONFIG_FILE \
  mise -C "${HOME}" exec -- "${nvim_bin}" --headless \
  "+Lazy! update" "+Lazy! clean" '+lua require("config.sync-parsers")' +qa
repo_mise exec -- chezmoi re-add --source "${physical_root}" "${nvim_dir}/lazy-lock.json"
repo_mise run check:security
repo_mise exec -- go -C dot test ./tests/workstation -run 'TestLazyLockPins|TestChezmoiRender'

printf 'Upgrade verified. Review git diff, then run: mise run full\n'
