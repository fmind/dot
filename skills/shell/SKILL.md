---
name: shell
description: "Write and lint portable POSIX sh, Bash, and Fish scripts (shellcheck, shfmt, traps)."
---

# Shell Portability & Safety

Keep shell scripts short, strict, and auditable.

Past `~100` lines, or once logic needs retries, structured JSON/YAML parsing, or branching, graduate to an internal Go CLI (`cmd/<repo>-ops`) per [go/foundation](../go/references/foundation/GUIDE.md) for compiled repo tools, or a PEP 723 Python script per [python/script](../python/references/script/GUIDE.md) for portable standalone scripts.

## Workflow

### 1. Pick strict dialect headers

- Use `#!/bin/sh` with `set -eu` for POSIX scripts, avoiding `[[ ]]`, arrays, `pipefail`, `$'...'`, and `local`.
- Use `#!/usr/bin/env bash` with `set -euo pipefail` when Bash features are needed.
- Use `#!/usr/bin/env fish` with `set -gx` (never `set -U`) in tracked Fish configs.

### 2. Keep data handling and prompts safe

- Parse JSON and YAML with jq or Go yq (`mikefarah/yq` using `strenv(VAL)`).
- Disable interactive prompts with non-interactive flags (`--yes`, `-y`, or `--no-input`) plus `</dev/null`.
- Pass positional arguments to `sh -c 'cmd "$1"' _ "$arg"` instead of interpolating strings into `eval`, `sed`, or `awk`.

### 3. Lint and format pinned tools

- Pin ShellCheck and shfmt in `mise.toml` per [mise](../mise/SKILL.md), and enable optional `.shellcheckrc` checks (`check-extra-masked-returns`, `check-set-e-suppressed`, `require-variable-braces`).
- Syntax-check Fish scripts one file per invocation.

```bash
shellcheck <script>
shfmt -d -i 2 -s <script>
# Fish scripts (one file per invocation):
fish --no-config --no-execute -- <script.fish>
fish_indent --check -- <script.fish>
```

## Gotchas

### Shell dialects and userland

- **ShellCheck `0.11+`/`0.12` vs `dash`**: ShellCheck permits POSIX.1-2024 `$'...'` ANSI quoting (`dash 0.5.12` silently misparses it as literal `$` rather than rejecting) and `SC3040` allows `pipefail` still rejected by older `/bin/sh`.
- **macOS Bash 3.2 empty arrays**: Under `set -u`, `"${arr[@]}"` fails when empty on Bash 3.2, so expand via `${arr[@]+"${arr[@]}"}`.
- **GNU vs BSD userland drift**: `sed -i`, `mktemp`, `date`, `readlink -f`, and `xargs -r` diverge between macOS and Linux, so stick to POSIX flags or graduate to Python.

### Exits, traps, and globs

- **Masked exits under `set -e`**: Split `local out; out="$(cmd)"` (never `local out="$(cmd)"`), check steps inside `if`/`&&`/`||` conditions explicitly, and collect background PIDs with `wait "$pid"`.
- **Signal traps**: Clean up and re-raise `INT` and `TERM` so callers see signal termination (`trap 'trap - EXIT; cleanup; trap - INT; kill -INT $$' INT`).
- **Empty globs and leading dashes**: Guard unmatched globs with `shopt -s nullglob` in Bash or `[ -e "$f" ] || continue` in POSIX, and prefix relative globs (`./*`) or pass `--`.

## Documentation

### External references

- [ShellCheck Wiki](https://www.shellcheck.net/wiki/)
- [shfmt](https://github.com/mvdan/sh)
- [POSIX Shell](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/V3_chap02.html)
- [Fish docs](https://fishshell.com/docs/current/)

### Companion skills

- [python/script](../python/references/script/GUIDE.md)
- [mise](../mise/SKILL.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
