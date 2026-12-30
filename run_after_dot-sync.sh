#!/bin/sh
# Sync declarative configs, shell profile blocks, and skill symlinks from configs/ and skills/,
# then pre-accept harness folder trust for allowlisted repos and this checkout.
set -eu
dot="${HOME}/.local/bin/dot"
# Bare apply can precede installation. `mise run full` defers hooks until dot is deployed.
[ -x "${dot}" ] && [ ! -d "${dot}" ] || exit 0
"${dot}" sync --source "${CHEZMOI_SOURCE_DIR}" --quiet >/dev/null
"${dot}" trust all "${CHEZMOI_SOURCE_DIR}" >/dev/null
