---
name: mise
description: "Configure mise.toml tasks, pins, mise.lock, env, and fnox secrets. Format with dprint and upgrade repo tools and deps."
---

# Mise

One project `mise.toml` owns tool pins and task commands, while Git hooks and CI choose when to run them.

Start from [repo-core.toml](templates/repo-core.toml) alongside [lychee.toml](templates/lychee.toml) and optional [typos.toml](templates/typos.toml), then layer stack tools and tasks from [go/foundation](../go/references/foundation/bootstrap.md), [python/foundation](../python/references/foundation/bootstrap.md), [infra/opentofu](../infra/references/opentofu.md), or [docs/site](../docs/references/site.md).

## Workflow

### 1. Pin and define tasks

- Pin exact tool versions per [tool-versions](references/tool-versions.md) and never commit tool binaries.
- Use standard task names from [task-conventions](references/task-conventions.md#task-vocabulary) with direct commands, `run` arrays, and `output = "summary"`.
- Keep read-only repo checks in tests and multi-step glue in `.mise/tasks/` before graduating to Go or Python.

### 2. Lock and validate

```bash
mise trust -y
mise lock
mise install
mise tasks validate
mise lock --check
mise run <task>
```

## Task guides

<!-- guides:start -->

- [dprint](references/dprint.md): Configure and format JSON, Markdown, TOML, and YAML with dprint.
- [fnox](references/fnox.md): Scope project and workstation secrets with fnox: fnox.toml, providers, fnox exec --only, and agent safety.
- [upgrade-tools](references/upgrade-tools.md): Upgrade one repo's mise tools, deps, Actions, and images.

<!-- guides:end -->

## Gotchas

- **`.env` shadows callers**: Keep overridable defaults like `PORT` in `${PORT:-8000}`, not `[env]` or `_.file = ".env"`.
- **Side-effect-free gates**: Keep `check`, `test`, `build`, and `all` read-only and offline.
- **Dirty trees**: Run `mise run all` in a [worktree](../git-delivery/references/worktree.md) snapshot when unrelated edits exist.
- **Never set `MISE_LOCKED=0`**: Pin missing tools in the project `mise.toml` rather than bypassing global lock mode.
- **`lychee` offline vs online**: Commit [lychee.toml](templates/lychee.toml) so `include_fragments = "full"` checks `#heading` anchors offline in `check`.
- **Stagger live link checks**: Keep online `lychee .` in weekly `secure` jobs with staggered crons to avoid rate limits.
- **`typos` scoping and allowlists**: Enable [typos.toml](templates/typos.toml) on human-facing repos, putting lowercase words in `extend-words` and symbols in `extend-identifiers`.
- **`typos` non-English blocks**: Wrap intentional foreign prose in `<!-- typos:off -->` / `<!-- typos:on -->` instead of polluting global dictionaries.

## Documentation

- [lefthook](../git-delivery/references/lefthook.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
