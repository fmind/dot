---
name: shell
description: "Write and lint portable POSIX sh, Bash, and Fish scripts (shellcheck, shfmt, traps)."
---

# Shell Portability & Safety

Keep shell scripts short, strict, and auditable.

Past `~100` lines, or when logic needs retries, JSON/YAML parsing, or branching, graduate out of shell.

Use an internal Go CLI (`cmd/<repo>-ops`) per [go/foundation](../go/references/foundation/GUIDE.md), or a PEP 723 script per [python/script](../python/references/script/GUIDE.md).

## Workflow

### 1. Strict dialect headers

- POSIX: `#!/bin/sh` with `set -eu` (no `[[ ]]`, arrays, `pipefail`, `$'...'`, or `local`).
- Bash: `#!/usr/bin/env bash` with `set -euo pipefail`.
- Fish: `#!/usr/bin/env fish` using `set -gx` (never `set -U`) in tracked configs.

### 2. Safe data and prompts

- Parse JSON/YAML with `jq` or Go `yq` (`mikefarah/yq` with `strenv(VAL)`).
- Disable prompts with `--yes`, `-y`, or `--no-input` plus `</dev/null`.
- Pass arguments as positionals (`sh -c 'cmd "$1"' _ "$arg"`) instead of interpolating into `eval`, `sed`, or `awk`.

### 3. Lint and format

- Pin ShellCheck and shfmt in `mise.toml` per [mise](../mise/SKILL.md) with `.shellcheckrc` extras (`check-extra-masked-returns`, `check-set-e-suppressed`, `require-variable-braces`).
- Syntax-check Fish scripts one file per invocation.

```bash
shellcheck <script>
shfmt -d -i 2 -s <script>
# Fish scripts (one file per invocation):
fish --no-config --no-execute -- <script.fish>
fish_indent --check -- <script.fish>
```

## Gotchas

- **ShellCheck vs `dash`**: Newer ShellCheck allows POSIX.1-2024 `$'...'` and `pipefail`, but older `dash` misparses `$'...'` as literal `$` or rejects `pipefail`.
- **macOS Bash 3.2 empty arrays**: Under `set -u`, `"${arr[@]}"` fails when empty on Bash 3.2, so expand via `${arr[@]+"${arr[@]}"}`.
- **GNU vs BSD drift**: `sed -i`, `mktemp`, `date`, `readlink -f`, and `xargs -r` diverge between macOS and Linux, so stick to POSIX flags or use Python.
- **Masked exits under `set -e`**: Split `local out; out="$(cmd)"` (never inline), check steps inside `if`/`&&`/`||` explicitly, and collect PIDs with `wait "$pid"`.
- **Signal traps**: Clean up and re-raise `INT` and `TERM` (`trap 'trap - EXIT; cleanup || true; trap - INT; kill -s INT $$' INT`) so callers see signal exit.
- **Empty globs and leading dashes**: Guard globs with `shopt -s nullglob` (Bash) or `[ -e "$f" ] || continue` (POSIX), and prefix `./*` or pass `--`.

## Documentation

- [python/script](../python/references/script/GUIDE.md)
- [mise](../mise/SKILL.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
