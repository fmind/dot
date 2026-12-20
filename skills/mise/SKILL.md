---
name: mise
description: "Configure mise.toml tasks, pins, mise.lock, and env. Format with dprint and upgrade repo tools and deps."
---

# Mise

One project `mise.toml` owns tool pins and task commands, while Git hooks and CI only choose when to invoke them.

All stack starters share [repo-core.toml](templates/repo-core.toml), with dedicated starters for Python ([python/foundation](../python/references/foundation/templates/mise.toml)), Go ([go/foundation](../go/references/foundation/templates/mise.toml)), standalone doc sites ([docs/site](../docs/references/site/templates/mise.toml)), and OpenTofu ([infra/opentofu](../infra/references/opentofu/templates/mise.toml)).

## Workflow

### 1. Pin exact tool versions

- Pin exact versions per [tool-versions.md](references/tool-versions.md) before installing copied scaffolds.
- Never commit downloaded tool binaries.

### 2. Keep tasks simple

- Favor direct commands, short `run` arrays, native CLI flags, `depends`, and per-task `output = "summary"` over inline script wrappers.
- Avoid `bash -c`, `sh -c`, crammed one-liners, and complex inline blobs.
- Keep rare multi-step glue short and flat (inline shell or `#!/usr/bin/env python3` only when earned), and move branching, retries, or parsing into a dedicated Python module or script.

### 3. Follow the shared task vocabulary

- Use the standard task names in [task-conventions.md](references/task-conventions.md#task-vocabulary) (`install`, `format`, `check`, `test`, `build`, `watch`, `doctor`, `all`).
- Match the shared subtask naming, concise output, and argument forwarding conventions.

### 4. Lock and validate

- Install pinned tools, validate task definitions and lockfile state, and invoke tasks through `mise run` in automation.

```bash
mise install
mise tasks validate
mise lock --check
mise run <task>
```

### 5. Verify callers

- Verify modified tasks and all hook or CI callers, and document any held-back version pin.

## Task guides

<!-- guides:start -->

- [dprint](references/dprint.md): Configure and format JSON, Markdown, TOML, and YAML with dprint.
- [upgrade-tools](references/upgrade-tools/GUIDE.md): Upgrade one repo's mise tools, uv deps, Actions, images.

<!-- guides:end -->

## Gotchas

### Environment and tasks

- **Do not shadow caller overrides with `.env`**: `[env]` keys and `_.file = ".env"` (`_.source` for shell scripts) override inherited process variables, so keep task-overridable defaults like `PORT` in `${PORT:-8000}` rather than `[env]` or `.env`.
- **Keep gates side-effect-free**: Never let `check`, `test`, `build`, or `all` publish, deploy, or spend, and keep consequential tasks explicit.
- **Isolate `mise run all` on dirty trees**: Test a materialized snapshot via [git-worktree](../git-delivery/references/git-worktree/GUIDE.md) when unrelated edits exist, since `all` inspects the full tree without rewriting files while `format` mutates files.

### Tool pins and lockfiles

- **Pin project tools in the project**: Declare every project tool (`kubectl`, `opentofu`, etc.) in the project's `mise.toml` via `mise use --pin <tool>` ([tool-versions.md](references/tool-versions.md)) instead of relying on global tools, and ask before adding `mise.toml` to a non-mise client repo.
- **Never set `MISE_LOCKED=0`**: Declare unlisted tools in the project rather than mutating the global lock, since global mise runs locked and fails `mise x <unlisted-tool>` outside a project (`No lockfile URL found ... (--locked mode)`).

## Documentation

- [mise](https://mise.jdx.dev)
- [Tasks](https://mise.jdx.dev/tasks/)
- [Settings](https://mise.jdx.dev/configuration/settings.html)
- [mise releases](https://github.com/jdx/mise/releases)
- [Changelog](https://github.com/jdx/mise/blob/main/CHANGELOG.md)
- [dprint](https://dprint.dev/)
- Companion skills: [lefthook](../git-delivery/references/lefthook.md), [github/ci-cd](../github/references/ci-cd/GUIDE.md).
