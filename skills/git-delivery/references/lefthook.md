---
name: lefthook
description: "Configure local Lefthook Git hooks via mise tasks."
---

# Lefthook

Thin Git hooks run fast staged checks on commit and delegate push verification to `mise run check` and `mise run test` so local hooks and CI never drift.

## Workflow

### 1. Pin and configure from templates

- Pin `lefthook` in `mise.toml` `[tools]` per [repo-core.toml](../../mise/templates/repo-core.toml), never in language dev deps.
- Copy `lefthook.yml` from [Python](../../python/references/foundation/templates/lefthook.yml), [Go](../../go/references/foundation/templates/lefthook.yml), [OpenTofu](../../infra/references/opentofu/templates/lefthook.yml), or [docs](../../docs/references/site/templates/lefthook.yml).
- Wire `lefthook install` into `mise run install` and run `lefthook validate` after edits.

## Principles

- **`pre-commit` (fast, staged)**: Use `glob_matcher: doublestar` with parallel `format` and `check` groups, nesting `piped: true` when two jobs share one glob.
- **Staged formatting and scans**: Set `stage_fixed: true` on each formatter leaf and run direct `betterleaks fs` on `{staged_files}` per [betterleaks](../../code-security/references/betterleaks.md#commands).
- **`pre-push` (fail-fast sequential)**: Set `piped: true` so `mise run check` gates `mise run test` (or `mise run build` on `docs` sites).
- **Direct commands**: Keep every `run:` to one direct tool command or `mise run <task>`, with no inline bash pipes, loops, `mktemp` wrappers, or hand-picked file lists.

## Gotchas

- **Use `jobs` instead of `commands`**: Top-level `jobs` run sequentially so `format` finishes before `check`, while each `group` sets `parallel: true` or `piped: true`.
- **Partial staging**: Lefthook stashes unstaged hunks during `pre-commit` when `stage_fixed: true` jobs run and restores them afterward.
- **Group-level `stage_fixed` is ignored**: Set `stage_fixed: true` on each leaf formatter job so Lefthook restages fixes and stashes unstaged hunks.
- **`--no-stage-fixed`**: Passing `--no-stage-fixed` disables Lefthook's stash guard so `betterleaks fs` reads the working tree instead of the staged index.
- **Scrub Git hook env in code**: Keep `pre-push` as plain `mise run test`, and drop `GIT_*` vars inside Git helpers targeting temp repos (`CleanGitEnv`).
- **Never pass `--no-verify`**: Fix hook failures per [commit-and-push](commit-and-push.md).
