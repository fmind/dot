---
name: lefthook
description: "Configure local Lefthook Git hooks via mise tasks."
---

# Lefthook

Thin Git hooks run fast staged checks on commit and delegate push verification to `mise run check` and `mise run test` so local hooks and CI never drift.

## Workflow

### 1. Pin and configure from template

- Pin `lefthook` in `mise.toml` `[tools]` per [repo-core.toml](../../mise/templates/repo-core.toml), never in language dev deps.
- Copy [lefthook.yml](../templates/lefthook.yml) and merge the matching formatter block from [Stack Formatter Deltas](#stack-formatter-deltas).
- Wire `lefthook install` into `mise run install` and run `lefthook validate` after edits.

## Stack formatter deltas

Add the matching job under `pre-commit.jobs[format].group.jobs` in [lefthook.yml](../templates/lefthook.yml).

On docs-only sites, replace `pre-push` `test` (`mise run test`) with `build` (`mise run build`).

Go:

```yaml
- name: Go
  glob: "**/*.go"
  run: golangci-lint fmt -- {staged_files}
  stage_fixed: true
```

Python:

```yaml
- name: Python
  glob: "**/*.py"
  group:
    piped: true
    jobs:
      - name: imports
        run: uv run --locked --no-sync ruff check --select=I --fix-only -- {staged_files}
        stage_fixed: true
      - name: code
        run: uv run --locked --no-sync ruff format -- {staged_files}
        stage_fixed: true
```

Shell:

```yaml
- name: Shell
  file_types: [text/x-sh, text/x-shellscript]
  run: shfmt -w -i 2 -s -- {staged_files}
  stage_fixed: true
```

OpenTofu:

```yaml
- name: OpenTofu
  glob: "**/*.{tf,tofu,tfvars,tftest.hcl,tofutest.hcl}"
  run: tofu fmt -- {staged_files}
  stage_fixed: true
```

## Principles

- **Base hooks and nesting**: Start from [lefthook.yml](../templates/lefthook.yml), nesting `piped: true` when two staged jobs share one glob and setting `stage_fixed: true` on each formatter leaf.
- **Secret scanning**: Run direct `betterleaks fs` on `{staged_files}` per [betterleaks](../../code-security/references/betterleaks.md#commands).
- **Direct commands**: Keep every `run:` to one direct tool command or `mise run <task>`, with no inline bash pipes, loops, `mktemp` wrappers, or hand-picked file lists.

## Gotchas

- **Use `jobs` instead of `commands`**: Top-level `jobs` run sequentially so `format` finishes before `check`, while each `group` sets `parallel: true` or `piped: true`.
- **Partial staging**: Lefthook stashes unstaged hunks during `pre-commit` when `stage_fixed: true` jobs run and restores them afterward.
- **Group-level `stage_fixed` is ignored**: Set `stage_fixed: true` on each leaf formatter job so Lefthook restages fixes and stashes unstaged hunks.
- **`--no-stage-fixed`**: Passing `--no-stage-fixed` disables Lefthook's stash guard so `betterleaks fs` reads the working tree instead of the staged index.
- **Scrub Git hook env in code**: Keep `pre-push` as plain `mise run test`, and drop `GIT_*` vars inside test helpers targeting temp repos.
- **Never pass `--no-verify`**: Fix hook failures per [commit-and-push](commit-and-push.md).
