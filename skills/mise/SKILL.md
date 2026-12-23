---
name: mise
description: "Configure mise.toml tasks, pins, mise.lock, and env. Format with dprint and upgrade repo tools and deps."
---

# Mise

One project `mise.toml` owns tool pins and task commands, while Git hooks and CI choose when to run them.

Templates: [repo-core.toml](templates/repo-core.toml), [Python](../python/references/foundation/templates/mise.toml), [Go](../go/references/foundation/templates/mise.toml), [docs](../docs/references/site/templates/mise.toml), [OpenTofu](../infra/references/opentofu/templates/mise.toml).

## Workflow

### 1. Pin and define tasks

- Pin exact versions per [tool-versions.md](references/tool-versions.md) and never commit tool binaries.
- Use standard names from [task-conventions.md](references/task-conventions.md#task-vocabulary) with direct commands, `run` arrays, and `output = "summary"`.
- Graduate branching or parsing glue into `cmd/<repo>-ops` (Go) or a Python module.

### 2. Lock and validate

```bash
mise install
mise tasks validate
mise lock --check
mise run <task>
```

## Task guides

<!-- guides:start -->

- [dprint](references/dprint.md): Configure and format JSON, Markdown, TOML, and YAML with dprint.
- [upgrade-tools](references/upgrade-tools/GUIDE.md): Upgrade one repo's mise tools, uv deps, Actions, images.

<!-- guides:end -->

## Gotchas

- **`.env` shadows callers**: Keep overridable defaults like `PORT` in `${PORT:-8000}`, not `[env]` or `_.file = ".env"`.
- **Side-effect-free gates**: Keep `check`, `test`, `build`, and `all` read-only and offline.
- **Dirty trees**: Run `mise run all` in a [git-worktree](../git-delivery/references/git-worktree.md) snapshot when unrelated edits exist.
- **Never set `MISE_LOCKED=0`**: Pin missing tools in the project `mise.toml` rather than bypassing global lock mode.

## Documentation

- [mise](https://mise.jdx.dev)
- [Tasks](https://mise.jdx.dev/tasks/)
- [lefthook](../git-delivery/references/lefthook.md)
- [github/ci-cd](../github/references/ci-cd/GUIDE.md)
