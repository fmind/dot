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

- **`pre-commit` (fast, staged)**: Use `glob_matcher: doublestar` with `**/*.{...}` globs (or `file_types` with `exclude` for extensionless scripts).
- **Staged formatting and scans**: Invoke formatters on `{staged_files}` with `stage_fixed: true`, and scan staged files per [betterleaks](../../code-security/references/betterleaks.md#commands).
- **`pre-push` (sequential)**: Run offline `mise run check` followed by `mise run test` (or `mise run build` on standalone doc sites).
- **Direct commands**: Keep every `run:` to one direct tool command or `mise run <task>`, with no inline bash pipes, loops, or hand-picked file lists.

## Gotchas

- **Use `jobs` instead of `commands`**: `jobs` run sequentially in list order so formatters finish before checks.
- **Partial staging**: Lefthook stashes unstaged hunks during `pre-commit` when `stage_fixed: true` jobs run and restores them afterward.
- **Extra staged scan**: Pair with `betterleaks stdin --git-diff` if `stage_fixed` is unused or force-staged files under `prefilter`-skipped paths (such as `dist/`) must be scanned pre-commit.
- **Scrub Git hook env vars**: Unset repo-targeting `GIT_*` env vars in `pre-push` when tests create temp Git repos.
- **Never pass `--no-verify`**: Fix hook failures per [git-add-commit-push](git-add-commit-push.md).

```bash
env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY mise run test
```

## Documentation

- [Lefthook](https://lefthook.dev)
- [Config reference](https://github.com/evilmartians/lefthook/tree/master/docs/configuration)
- [mise](../../mise/SKILL.md)
- [ci-cd](../../github/references/ci-cd/GUIDE.md)
