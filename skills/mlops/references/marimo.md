---
name: marimo
description: "Reactive marimo Python notebooks and apps, export, and agent pairing."
---

# Marimo Notebooks

Author reactive Python notebooks and apps.

Install upstream skills only after vetting per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Workflow

### 1. Edit with disk reload

- Declare `marimo` in `[dependency-groups] dev` or run standalone PEP 723 notebooks.
- Keep typed business logic in `src/` modules called from thin cells because `ty` cannot type-check untyped `@app.cell` parameters.
- Prefer a plain script when reactivity is unneeded, and keep loopback binding plus token auth enabled.
- In foundation repos, add `"notebooks/**/*.py" = ["ANN", "B018", "D100", "PLC0415"]` under `[tool.ruff.lint.per-file-ignores]` for display expressions and cell parameters.

```bash
marimo edit --watch notebook.py
# standalone PEP 723 notebook:
uv run --no-project --with marimo marimo edit notebook.py
```

### 2. Check strictly before fixing

- Run `marimo check --strict` (fails on warnings), scope `--fix` to the target file, inspect the diff, and re-run `--strict`.
- Avoid `--unsafe-fixes` without explicit review.

```bash
marimo check --strict notebook.py
# optional targeted fix:
marimo check --fix notebook.py && marimo check --strict notebook.py
```

### 3. Export deliberately

- Remember `marimo export html` executes cells (source and outputs may carry private data) and `marimo run` executes Python server-side.

## Agent Pairing (`marimo pair`)

### Discovery and execution

- Native `marimo pair` replaces `curl` and `jq` wrapper scripts (`marimo pair --help` lists installed flags).
- Scope discovery with `--url <URL>`, follow each JSON response's `next` recovery command, and remember headless servers have no session until opened in a browser.
- Never edit a paired notebook `.py` file directly on disk because edits must go through `marimo._code_mode`.

```bash
marimo pair list
marimo pair execute --notebook <ID> --code '<expr>'   # or --file -
```

### Safety and auth

- Keep tokens in private files (`--token-password-file`, `--token-file`, or `MARIMO_TOKEN`), never CLI args, and treat server logs as sensitive.
- Use `--no-token` only for isolated local work.
- Require task authority before pairing (executes kernel code) or calling `ctx.packages.add` (mutates dependencies).
- Keep optional edit hooks read-only so `--fix` never loops.

```bash
# read-only edit hook check:
marimo check --strict --ignore-scripts "<edited-file>"
```

## Official Skills

- Review upstream `marimo-team/skills` per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) (`marimo-team/marimo-pair` is superseded by `marimo pair`).
- Verify Pyodide package support before proposing `marimo export html-wasm`.

## Documentation

- [marimo docs](https://docs.marimo.io)
- [Agent pairing](https://docs.marimo.io/guides/generate_with_ai/marimo_pair/)
- [marimo releases](https://github.com/marimo-team/marimo/releases)
- [foundation](../../python/references/foundation/GUIDE.md)
- [project-setup](../../agent-harnesses/references/project-setup.md)
- [sql](../../sql/SKILL.md)
