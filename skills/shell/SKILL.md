---
name: shell
description: "Write and lint portable POSIX sh, Bash, and Fish scripts (shellcheck, shfmt, traps)."
license: MIT
metadata:
  kind: task
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/shell
  created: "2026-11-22"
  updated: "2026-12-06"
---

# Shell Scripting, Portability & Safety

Keep shell scripts small, strict, and auditable across `POSIX sh`, `bash`, `zsh`, and `fish` (bootstraps, entrypoints, Fish functions, git hooks, CI `run:` blocks). Once logic passes `~100` lines or needs retries, structured JSON/YAML parsing, or complex branching, graduate to a PEP 723 Python script ([python/script](../python/references/script/GUIDE.md)).

## Workflow

1. **Pick a dialect-true shebang and strict header**:
   - **POSIX `sh`**: `#!/bin/sh` + `set -eu` (no `[[ ]]`, arrays, `pipefail`, `$'...'`, or non-POSIX `local`).
   - **Bash / Zsh**: `#!/usr/bin/env bash` + `set -euo pipefail` (Zsh: `emulate -L zsh` + `set -euo pipefail`).
   - **Fish**: `#!/usr/bin/env fish` (use `set -gx`, never `set -U`, in tracked configs).
1. **Quote expansions & avoid injection**: quote `"${var}"`/`"$(cmd)"`, use arrays `"${arr[@]}"` (or `set --` in `sh`), pass `--` before paths (`rm -rf -- "${dir:?}/sub"`), split `local out; out="$(cmd)"` so `set -e` sees failures, and pass positional args to `sh -c 'cmd "$1"' _ "$arg"` (never interpolate into `eval`/`sed`/`awk`).
1. **Traps, structured data & safe iteration**: use `mktemp -d` with `trap cleanup EXIT; trap 'trap - EXIT; cleanup; trap - INT; kill -INT $$' INT; trap 'trap - EXIT; cleanup; trap - TERM; kill -TERM $$' TERM`, disable prompts (`--yes`, `</dev/null`), parse JSON/YAML via `jq` / Go `yq` (`mikefarah/yq`, `strenv(VAL)`), and iterate files via `find -exec ... +` or `while IFS= read -r -d '' f; do ...; done < <(find ... -print0)`.
1. **Verify with deterministic linters and syntax checks**:

   ```bash
   shellcheck -- <scripts...>
   shfmt -d -i 2 -s -- <scripts...>
   sh -n -- <posix-script>
   bash -n -- <bash-script>
   zsh -n -- <zsh-script>
   fish --no-config --no-execute -- <fish-script>
   fish --no-config -c 'fish_indent --check < <fish-script>'
   ```

   `-n` and `--no-execute` parse one script per invocation (loop over multiple files rather than passing a list). Enable optional `.shellcheckrc` checks like `enable=check-extra-masked-returns` where supported. Project `shfmt`/`shellcheck` flags take precedence. Pin `shellcheck` and `shfmt` per project in `mise.toml` ([mise](../mise/SKILL.md)).

## Gotchas

- **`set -e` exit masking**: `set -e` is disabled inside `if`/`&&`/`||` conditions and function calls within them. Check critical steps explicitly and collect background PIDs with `wait "$pid"`.
- **Empty globs, empty arrays, & leading-dash filenames**: unmatched globs pass literal `*` unless `shopt -s nullglob` (Bash) or `[ -e "$f" ] || continue` (POSIX) guards the loop. Prefix relative globs (`./*`) or pass `--` so `-` filenames cannot become flags. On macOS Bash 3.2 under `set -u`, empty `"${arr[@]}"` errors; expand via `${arr[@]+"${arr[@]}"}`.
- **GNU vs BSD userland drift**: `sed -i`, `mktemp`, `date`, `readlink -f`, and `xargs -r` behave differently on macOS vs Linux. Stick to POSIX flags or move cross-platform scripts to Python.

## Documentation

- [ShellCheck Wiki](https://www.shellcheck.net/wiki/) · [shfmt](https://github.com/mvdan/sh) · [POSIX Shell](https://pubs.opengroup.org/onlinepubs/9799919799/utilities/V3_chap02.html) · [Fish docs](https://fishshell.com/docs/current/)
- Companions: [python/script](../python/references/script/GUIDE.md), [mise](../mise/SKILL.md), [github/ci-cd](../github/references/ci-cd/GUIDE.md), [subagent](../subagent/SKILL.md).
