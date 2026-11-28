---
name: marimo
description: "Reactive marimo Python notebooks and apps, export, and agent pairing."
---

# Marimo Notebooks

Author reactive Python notebooks and apps; install upstream skills via [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Workflow

1. **Edit with disk reload (`0.26.0+`)**: declare `marimo>=0.26.0` in `[dependency-groups] dev` for typed repos (or run standalone PEP 723 notebooks via `uv run --with 'marimo>=0.26.0' marimo`) and launch `marimo edit --watch notebook.py`. In Python foundation repos, add `"notebooks/**/*.py" = ["B018", "N803"]` under `[tool.ruff.lint.per-file-ignores]` (`B018` for trailing display expressions, `N803` for capitalized imported classes passed as cell args) and `extend_exclude = ["^notebooks/"]` under `[tool.deptry]` (deptry flags `.py` notebooks as runtime code). Keep typed business logic in `src/` modules called from thin cells (`ty` cannot type-check untyped `@app.cell` parameters; prefer a plain Python script when reactivity is unneeded). Keep loopback binding and token auth enabled because cells can access local files, networks, and credentials.
1. **Check before fixing**: run `marimo check --strict notebook.py` (fails on warnings). Scope `marimo check --fix notebook.py` to the target file, inspect the diff, and re-run `--strict`; avoid `--unsafe-fixes` without review.
1. **Export deliberately**: `marimo export html` executes cells (source and outputs may carry private data), and `marimo run` still executes Python server-side.

## Agent pairing

marimo `0.26.0+` ships native `marimo pair` (replacing `curl`/`jq` wrapper scripts). Check `marimo pair --help` for installed flags: list open browser sessions via `marimo pair list`, and run cells via `marimo pair execute --notebook <ID>` (use `--url <URL>` to restrict discovery to one server; returns JSON with a `next` recovery command; headless servers have no session until opened in a browser). Never edit a paired notebook `.py` file directly on disk; use `marimo._code_mode`. Keep tokens in private files (`marimo edit --token-password-file <file>`, `marimo pair ... --token-file <file>`, or `MARIMO_TOKEN`), never CLI args, and treat server logs as sensitive (they print tokenized URLs). Use `--no-token` only for isolated local work.

Pairing executes kernel code and `ctx.packages.add` mutates project dependencies; both require task authority. Optional edit hooks should run read-only `marimo check --strict --ignore-scripts "<edited-file>"`, keeping `--fix` manual to prevent hook loops.

## Official Skills

Review upstream `marimo-team/skills` per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) (`marimo-team/marimo-pair` is superseded by `marimo pair`). Verify Pyodide package support before proposing `marimo export html-wasm`.

## Documentation

- [marimo docs](https://docs.marimo.io) · [Agent pairing](https://docs.marimo.io/guides/generate_with_ai/marimo_pair/) · [Releases](https://github.com/marimo-team/marimo/releases)
- Companion skills: [foundation](../../python/references/foundation/GUIDE.md), [project-setup](../../agent-harnesses/references/project-setup.md), [sql](../../sql/SKILL.md).
