#!/bin/sh
# Pre-accept coding-harness folder trust for owner-allowlisted repositories under
# configured workspaces and this source directory, and add selected repositories
# to agy's Remote Control projects; `dot trust` only adds missing entries.
set -eu
dot="${HOME}/.local/bin/dot"
# Bare apply can precede installation; `mise run full` defers hooks until dot is deployed.
[ -x "${dot}" ] || exit 0
# One call pays the CLI startup once.
"${dot}" trust all "${CHEZMOI_SOURCE_DIR}" >/dev/null
