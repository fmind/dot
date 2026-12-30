---
name: shell
description: "Write and lint portable POSIX sh, Bash, and Fish scripts (shellcheck, shfmt, traps)."
---

# Shell Portability & Safety

Keep shell scripts minimal, strict, and auditable, reserving them for thin bootstrap, hooks, and wrappers.

Shell is fragile and weakly typed, so graduate early, well before `~100` lines or whenever logic needs retries, JSON/YAML parsing, or branching.

Prefer an internal Go CLI per [go/foundation](../go/references/foundation/GUIDE.md) first, or a PEP 723 script per [python/script](../python/references/script.md) when Python fits better.

## Workflow

### 1. Strict dialect headers

- POSIX: `#!/bin/sh` with `set -eu` (no `[[ ]]`, arrays, `pipefail`, `$'...'`, or `local`).
- Bash: `#!/usr/bin/env bash` with `set -euo pipefail`.
- Fish: `#!/usr/bin/env fish` using `set -gx` (never `set -U`) in tracked configs.

### 2. Safe data and prompts

- Parse JSON/YAML with `jq` or Go `yq` (`mikefarah/yq` with `strenv(VAL)`).
- Disable prompts with `--yes`, `-y`, or `--no-input` plus `</dev/null`.
- Pass arguments as positionals (`sh -c 'cmd "$1"' _ "$arg"`) instead of interpolating into `eval`, `sed`, or `awk`.
- Set `LC_ALL=C` around ASCII regex ranges (`[a-z0-9]`).

### 3. Lint and format

- Pin ShellCheck and shfmt in `mise.toml` per [mise](../mise/SKILL.md), copy [shellcheckrc](templates/shellcheckrc) to `.shellcheckrc`, and add the Shell delta in [lefthook](../git-delivery/references/lefthook.md#stack-formatter-deltas).
- Syntax-check Fish scripts one file per invocation.

```bash
shellcheck <script>
shfmt -d -i 2 -s <script>
dash -n <posix-script>
# Fish scripts (one file per invocation):
fish --no-config --no-execute -- <script.fish>
fish_indent --check -- <script.fish>
```

## Gotchas

- **ShellCheck vs `dash`**: Newer ShellCheck allows POSIX.1-2024 `$'...'` and `pipefail`, but older `dash` misparses `$'...'` as literal `$` or rejects `pipefail`.
- **macOS Bash 3.2 arrays**: Under `set -u`, empty `"${arr[@]}"` and `"${#arr[@]}"` fail (`[ -n "${arr[0]+x}" ]` and `${arr[@]+"${arr[@]}"}` stay safe).
- **macOS Bash 3.2 `errexit`**: Guard `shopt -s inherit_errexit 2>/dev/null || true` and wrap function subshells as `$(set -e; fn ...)` for `SC2311`.
- **GNU vs BSD drift**: `sed -i`, `mktemp`, `date`, `readlink -f`, and `xargs -r` diverge between macOS and Linux, so stick to POSIX flags, Go, or Python.
- **Masked exits under `set -e`**: Split `local out; out="$(cmd)"` (never inline), check steps inside `if`/`&&`/`||` explicitly, and collect PIDs with `wait "$pid"`.
- **Signal traps**: Clean up and re-raise `INT` and `TERM` (`trap 'trap - EXIT; cleanup || true; trap - INT; kill -s INT $$' INT`) so callers see signal exit.
- **Empty globs and leading dashes**: Guard globs with `shopt -s nullglob` (Bash) or `[ -e "$f" ] || continue` (POSIX), and prefix `./*` or pass `--`.

## Documentation

- [python/script](../python/references/script.md)
- [mise](../mise/SKILL.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
