#!/bin/sh
# Merge declarative JSON/JSONC specs from configs/ into host-shared config files,
# then pre-accept harness folder trust for allowlisted repos and this checkout.
set -eu
dot="${HOME}/.local/bin/dot"
# Bare apply can precede installation; `mise run full` defers hooks until dot is deployed.
[ -x "${dot}" ] || exit 0
"${dot}" sync --source "${CHEZMOI_SOURCE_DIR}" --quiet >/dev/null
"${dot}" trust all "${CHEZMOI_SOURCE_DIR}" >/dev/null
