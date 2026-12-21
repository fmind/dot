---
name: lefthook
description: "Configure local Lefthook Git hooks via mise tasks."
---

# Lefthook

Thin Git hooks running fast staged checks on commit and delegating push verification to `mise run check` plus `mise run test` so local hooks and CI never drift. Lefthook owns _when_, and [mise](../../mise/SKILL.md) owns the pinned tools and full gates.

## Workflow

### 1. Pin Lefthook in `mise.toml`

- Declare `lefthook` in `mise.toml` `[tools]` ([Python stack](../../python/references/foundation/GUIDE.md) included), never in language dev dependencies.

### 2. Configure thin hooks from templates

- Copy `lefthook.yml` from the [Python](../../python/references/foundation/templates/lefthook.yml), [Go](../../go/references/foundation/templates/lefthook.yml), [OpenTofu](../../infra/references/opentofu/templates/lefthook.yml), or [docs](../../docs/references/site/templates/lefthook.yml) template.
- Keep `pre-commit` fast on staged files and run offline `check` plus `test` (or `build:docs`) on `pre-push` ([task conventions](../../mise/references/task-conventions.md#conventions)).

### 3. Activate and validate

- Wire `lefthook install` into `mise run install`, and validate hook syntax after editing `lefthook.yml`.

```bash
lefthook validate
```

## Principles

- **`pre-commit` (fast, staged-focused)**: Invoke formatters directly on `{staged_files}` (`stage_fixed: true`) without wrapping one-liners in mise subtasks, and scan staged files via `betterleaks fs -l warn --redact=100 --no-banner -- {staged_files}` (relies on `stage_fixed: true` stashing unstaged hunks; fall back to `bash -euo pipefail -c 'git diff --cached --no-ext-diff --no-textconv --no-color --src-prefix=a/ --dst-prefix=b/ | betterleaks stdin --git-diff --redact=100 --no-banner'` only when a repo has no `stage_fixed` jobs and needs strict index-only diffing).
- **`pre-push` (sequential)**: Run offline `mise run check` (including lint and type checks) followed by `mise run test` (or `mise run build:docs` on standalone doc sites) so checks and test workers do not starve CPU.
- **`post-commit` (optional)**: Rebuild or reinstall local CLI packages when build inputs changed (non-blocking).
- **Direct commands, zero inline scripts**: Keep every job's `run:` to a direct tool command on `{staged_files}` or `mise run <task>` with a descriptive `name` (`format Python`, `run check`, `run test`), never embedding multi-line shell blocks, loops, or conditionals in `lefthook.yml`.

## Gotchas

- **Default globs vs `glob_matcher: doublestar`**: Extension globs like `*.py` and `*.{json,md}` already match nested files and dot-directories without `glob_matcher: doublestar`, so add it only when using subdirectory-scoped `**/` patterns or excludes.
- **Prefer `jobs` over legacy `commands`**: `jobs` run sequentially in list order so formatters finish before checks.
- **Partial staging hides unstaged hunks**: Lefthook stashes unstaged hunks during `pre-commit` and restores them afterwards.
- **Scrub Git hook env vars for Git-creating tests**: Git sets `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, and `GIT_OBJECT_DIRECTORY` during hooks, hijacking tests that initialize temporary Git repos or worktrees. Strip them in test fixtures or the `pre-push` command (`env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY mise run test`).
- **Never pass `--no-verify`**: Heal hook failures per [git-add-commit-push](git-add-commit-push.md).

## Documentation

- [Lefthook](https://lefthook.dev)
- [Config reference](https://github.com/evilmartians/lefthook/tree/master/docs/configuration)
- [Lefthook releases](https://github.com/evilmartians/lefthook/releases) ([changelog](https://github.com/evilmartians/lefthook/blob/master/CHANGELOG.md))
- Companion skills: [mise](../../mise/SKILL.md), [ci-cd](../../github/references/ci-cd/GUIDE.md), [betterleaks](../../code-security/references/betterleaks.md).
