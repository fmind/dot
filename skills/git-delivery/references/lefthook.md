---
name: lefthook
description: "Configure local Lefthook Git hooks via mise tasks."
---

# Lefthook

Thin Git hooks delegating every check to `mise run <task>` so local hooks and CI never drift. Lefthook owns _when_, and [mise](../../mise/SKILL.md) owns _what_.

## Workflow

1. **Pin**: declare `lefthook` in `mise.toml` `[tools]` ([Python stack](../../python/references/foundation/GUIDE.md) included), never in language dev dependencies.
1. **Configure**: copy `lefthook.yml` from the [Python](../../python/references/foundation/templates/lefthook.yml), [OpenTofu](../../infra/references/opentofu/templates/lefthook.yml), or [docs](../../docs/references/site/templates/lefthook.yml) template, keeping `pre-commit` fast on staged files and running full `check` + `test` (or `build:docs`) on `pre-push` ([task conventions](../../mise/references/task-conventions.md#conventions)).
1. **Activate**: wire `lefthook install` into `mise run install` and `lefthook validate` into `check:tasks`.

## Principles

- **pre-commit** (fast, staged-focused): format `{staged_files}` (`stage_fixed: true`), run `check:leaks:staged`, plus fast language lint/type checks scoped by `glob` (e.g., `check:lint` and `check:types` on Python files).
- **pre-push** (sequential): full `check` (`check:local` + `check:network`) followed by `test` (or `build:docs` on standalone doc sites) so checks and test workers do not starve CPU.
- **post-commit** (optional): rebuild/reinstall local CLI packages when build inputs changed (non-blocking).
- **Delegate only, zero inline scripts**: keep every job's `run:` to one simple command (`mise run <task>` or a direct formatter on `{staged_files}`) with a descriptive `name` (`format Python`, `check`, `test`). Never embed multi-line shell blocks, loops, or conditionals in `lefthook.yml`. Formatters accept `{staged_files}` via [argument forwarding](../../mise/references/task-conventions.md#conventions) while `check` and `test` inspect the full tree.

## Gotchas

- **Set `glob_matcher: doublestar` at the root of `lefthook.yml`**: required so recursive globs like `**/*.py` and `**/*.{json,md}` match nested files.
- **Prefer `jobs` over legacy `commands`**: `jobs` run sequentially in list order so formatters finish before checks.
- **Partial staging hides unstaged hunks**: Lefthook stashes unstaged hunks during `pre-commit` and restores them afterwards.
- **Scrub Git hook env vars for Git-creating tests**: Git sets `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, and `GIT_OBJECT_DIRECTORY` during hooks, which hijacks tests that initialize temporary Git repos or worktrees unless stripped in test fixtures or the `pre-push` command (`env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY mise run test`).
- **Never pass `--no-verify`**: heal hook failures per [git-add-commit-push](git-add-commit-push.md).

## Documentation

- [Lefthook](https://lefthook.dev) · [Config reference](https://github.com/evilmartians/lefthook/tree/master/docs/configuration) · [releases](https://github.com/evilmartians/lefthook/releases) · [changelog](https://github.com/evilmartians/lefthook/blob/master/CHANGELOG.md)
- Companion skills: [mise](../../mise/SKILL.md), [ci-cd](../../github/references/ci-cd/GUIDE.md), [betterleaks](../../code-security/references/betterleaks.md).
