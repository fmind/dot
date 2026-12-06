#!/bin/sh
# Docs: https://github.com/sharkdp/bat#adding-new-themes
# Runs after every apply, once the theme external is written. A run_onchange_ hash
# would read the theme before this apply refreshes it and rebuild one apply late, so
# a stamp of the theme and bat version skips the ~0.6 s rebuild instead.
set -eu
bat="${HOME}/.local/share/mise/shims/bat"
theme="${HOME}/.config/bat/themes/fmind.tmTheme"
# Bare apply can precede installation; `mise run full` defers hooks until bat is installed.
[ -x "${bat}" ] && [ -f "${theme}" ] || exit 0
cache="$("${bat}" --cache-dir)"
checksum="$(cksum <"${theme}")"
version="$("${bat}" --version)"
current="${checksum} ${version}"
stamp="${cache}/fmind-theme.stamp"
previous=""
[ -f "${stamp}" ] && previous="$(cat "${stamp}")"
[ "${previous}" = "${current}" ] && exit 0
"${bat}" cache --build >/dev/null
printf '%s\n' "${current}" >"${stamp}"
