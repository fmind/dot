---
name: marimo
description: "Reactive marimo Python notebooks and apps, export, and agent pairing."
---

# Marimo Notebooks

Author reactive Python notebooks and apps.

Upstream `marimo-team/marimo-pair` is superseded by native `marimo pair`. Vet other vendor skills per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Workflow

### 1. Edit with disk reload

- Declare `marimo` in `[dependency-groups] dev` or run standalone PEP 723 notebooks, keeping plain scripts when reactivity is unneeded.
- Keep typed logic in `src/` called from thin cells because `ty` cannot type-check untyped `@app.cell` parameters.
- Add `"notebooks/**/*.py" = ["ANN", "B018", "D100", "N803", "PLC0415"]` under `[tool.ruff.lint.per-file-ignores]` in foundation repos.

```bash
marimo edit --watch notebook.py
uv run --no-project --with marimo marimo edit notebook.py
```

### 2. Check and export safely

- Run `marimo check --strict` (fails on warnings), scope `--fix` to target files without `--unsafe-fixes`, inspect the diff, and re-run `--strict`.
- `marimo export html` executes cells (outputs may carry private data) and `marimo run` runs Python server-side, so check Pyodide support before `export html-wasm`.

```bash
marimo check --strict notebook.py
marimo check --fix notebook.py && marimo check --strict notebook.py
```

## Agent Pairing (`marimo pair`)

- **Native pairing**: `marimo pair` replaces `curl` and `jq` wrappers, taking `--url <URL>` and returning JSON `next` recovery commands.
- Headless servers have no session until opened in a browser.
- **No direct disk edits**: Never edit a paired notebook `.py` file on disk because edits must go through `marimo._code_mode`.
- **Auth and scope**: Pass tokens via `--token-password-file`, `--token-file`, or `MARIMO_TOKEN` (never CLI args), using `--no-token` only locally.
- Require task authority before pairing or calling `ctx.packages.add`, and keep edit hooks read-only (`--ignore-scripts`) so `--fix` never loops.

```bash
marimo pair list
marimo pair execute --notebook <ID> --code '<expr>'   # or --file -
marimo check --strict --ignore-scripts "<edited-file>"
```
