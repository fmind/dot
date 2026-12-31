---
name: marimo
description: "Build reactive marimo Python notebooks and apps with clean Ruff overrides and safe exports."
---

# Marimo Notebooks

Author reactive Python notebooks and apps (`marimo`), keeping plain Python scripts when reactivity is unneeded.

## Workflow

### 1. Edit with disk reload and clean lint overrides

- Declare `marimo` in `[dependency-groups] dev` or run standalone PEP 723 notebooks.
- Keep typed logic in `src/` called from thin cells because `ty` cannot type-check untyped `@app.cell` parameters.
- Add per-file Ruff ignores for notebook cells (`["ANN", "ARG001", "B018", "PLC0415"]`, plus `"D100"` and `"D103"` if docstring rules are enabled) under `[tool.ruff.lint.per-file-ignores]`.

```bash
marimo edit --watch notebook.py
uv run --no-project --with marimo marimo edit notebook.py
```

### 2. Check and export safely

- Run `marimo check --strict` (fails on warnings), scope `--fix` to target files without `--unsafe-fixes`, inspect the diff, and re-run `--strict`.
- `marimo export html` executes cells (outputs may carry private data) and `marimo run` runs Python server-side, so verify Pyodide support before `export html-wasm`.

```bash
marimo check --strict notebook.py
marimo check --fix notebook.py && marimo check --strict notebook.py
```
