---
name: lefthook
description: "Configure local Lefthook Git hooks via mise tasks."
---

# Lefthook

Thin Git hooks run fast staged checks on commit and delegate push verification to `mise run check` and `mise run test` so local hooks and CI never drift.

Lefthook owns _when_, and [mise](../../mise/SKILL.md) owns the pinned tools and full gates.

## Workflow

### 1. Pin Lefthook in `mise.toml`

- Declare `lefthook` in `mise.toml` `[tools]` per [repo-core.toml](../../mise/templates/repo-core.toml), never in language dev dependencies.

### 2. Configure thin hooks from templates

- Copy `lefthook.yml` from the [Python](../../python/references/foundation/templates/lefthook.yml), [Go](../../go/references/foundation/templates/lefthook.yml), [OpenTofu](../../infra/references/opentofu/templates/lefthook.yml), or [docs](../../docs/references/site/templates/lefthook.yml) template.
- Keep `pre-commit` fast on staged files and run offline `check` plus `test` (or `build`) on `pre-push` per [task conventions](../../mise/references/task-conventions.md#conventions).

### 3. Activate and validate

- Wire `lefthook install` into `mise run install`, and validate hook syntax after editing `lefthook.yml`.

```bash
lefthook validate
```

## Principles

### Hook stages

- **`pre-commit` (fast, staged-focused)**: Set `glob_matcher: doublestar` with `**/*.{...}` globs, invoke formatters directly on `{staged_files}` with `stage_fixed: true`, and scan staged diffs via `betterleaks stdin --git-diff`.
- **`pre-push` (sequential)**: Run offline `mise run check` followed by `mise run test` (or `mise run build` on standalone doc sites) so workers do not starve CPU.
- **`post-commit` (optional)**: Rebuild or reinstall local CLI packages when build inputs changed (non-blocking).

### Command style and narrow exceptions

- **Direct commands**: Keep every `run:` to a direct tool command on `{staged_files}` or `mise run <task>` with a descriptive `name`.
- **No inline scripts**: Avoid multi-line shell blocks, loops, or conditionals in `lefthook.yml` outside the single-line staged diff leak pipe.
- **Index-only leak scan**: Pipe `git diff --cached` into `betterleaks stdin --git-diff --config .betterleaks.toml` so unstaged working-tree edits never fail unrelated commits.

```bash
# default staged index-diff secret scan:
bash -euo pipefail -c 'git -c core.quotepath=false diff --cached --text --no-ext-diff --no-textconv --no-color --src-prefix=a/ --dst-prefix=b/ | betterleaks stdin --git-diff --config .betterleaks.toml -l warn --redact=100 --no-banner'
```

## Gotchas

- **Explicit `glob_matcher: doublestar`**: Set `glob_matcher: doublestar` with `**/*.{...}` globs consistently across repos so nested paths, root exclusions, and subdirectory patterns stay unambiguous.
- **Prefer `jobs` over legacy `commands`**: `jobs` run sequentially in list order so formatters finish before checks.
- **Partial staging hides unstaged hunks**: Lefthook stashes unstaged hunks during `pre-commit` and restores them afterwards.
- **Scrub Git hook env vars**: Git sets `GIT_DIR`, `GIT_WORK_TREE`, `GIT_INDEX_FILE`, `GIT_COMMON_DIR`, and `GIT_OBJECT_DIRECTORY` during hooks, which hijacks tests creating temp Git repos.
- **Never pass `--no-verify`**: Heal hook failures per [git-add-commit-push](git-add-commit-push.md).

```bash
# strip Git hook env vars in pre-push when tests create temporary Git repos:
env -u GIT_DIR -u GIT_WORK_TREE -u GIT_INDEX_FILE -u GIT_COMMON_DIR -u GIT_OBJECT_DIRECTORY mise run test
```

## Documentation

- [Lefthook](https://lefthook.dev)
- [Config reference](https://github.com/evilmartians/lefthook/tree/master/docs/configuration)
- [Lefthook releases](https://github.com/evilmartians/lefthook/releases)
- [Lefthook changelog](https://github.com/evilmartians/lefthook/blob/master/CHANGELOG.md)
- [mise](../../mise/SKILL.md)
- [ci-cd](../../github/references/ci-cd/GUIDE.md)
- [betterleaks](../../code-security/references/betterleaks.md)
