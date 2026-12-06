#!/bin/sh
# Merge declarative JSON/JSONC specs from configs/ into host-shared configuration files.
# Runs before run_after_dot-trust.sh so fresh machines have synced configs before trust updates.
set -eu
dot="${HOME}/.local/bin/dot"
# Bare apply can precede installation; `mise run full` defers hooks until dot is deployed.
[ -x "${dot}" ] || exit 0
"${dot}" sync --source "${CHEZMOI_SOURCE_DIR}" --quiet >/dev/null
