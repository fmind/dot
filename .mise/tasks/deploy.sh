#!/usr/bin/env bash
#MISE description="Install static dot Go binary from this checkout"
#MISE depends=["build"]
set -euo pipefail

bin_dir="${HOME}/.local/bin"
mkdir -p "${bin_dir}"
tmp="$(mktemp "${bin_dir}/.dot.XXXXXX")"
trap 'rm -f "${tmp}"' EXIT INT TERM
install -m 755 dot/dist/dot "${tmp}"
mv -f "${tmp}" "${bin_dir}/dot"
