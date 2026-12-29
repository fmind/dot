#!/usr/bin/env bash
#MISE description="Audit or update repository workflows and skill workflow templates via arbitre"
#MISE hide=true
set -euo pipefail

mode="${1:---audit}"
targets=(.github/workflows/*.yml)
if [ "${mode}" = "--audit" ] && [ -f .github/dependabot.yml ]; then
  targets+=(.github/dependabot.yml)
fi

found="$(find skills -path '*/templates/*.yml' -type f)"
sorted="$(printf '%s\n' "${found}" | LC_ALL=C sort)"
while IFS= read -r wf; do
  [ -n "${wf}" ] || continue
  if grep -q '^jobs:' "${wf}" && grep -q '^on:' "${wf}"; then
    targets+=("${wf}")
  fi
done <<<"${sorted}"

if [ "${mode}" = "--update" ]; then
  exec arbitre update --apply "${targets[@]}"
fi
exec arbitre --online=strict "${targets[@]}"
