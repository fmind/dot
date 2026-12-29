#!/usr/bin/env bash
#MISE description="Install locked repository tools without loading global mise config"
#MISE hide=true
set -euo pipefail

env -u MISE_GLOBAL_CONFIG_FILE -u MISE_SYSTEM_CONFIG_FILE \
  MISE_IGNORED_CONFIG_PATHS="${MISE_CONFIG_DIR:-${XDG_CONFIG_HOME:-${HOME}/.config}/mise}" \
  mise --locked install -y
