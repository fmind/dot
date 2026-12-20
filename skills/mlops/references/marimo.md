---
name: marimo
description: "Reactive marimo Python notebooks and apps, export, and agent pairing."
---

# Marimo Notebooks

Author reactive Python notebooks and apps. Install upstream skills via [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Workflow

### 1. Edit with disk reload

- Declare `marimo` in `[dependency-groups] dev` (or run standalone PEP 723 notebooks via `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --no-project --with marimo marimo`).
- Keep typed business logic in `src/` modules called from thin cells (`ty` cannot type-check untyped `@app.cell` parameters), prefer a plain script when reactivity is unneeded, and keep loopback binding and token auth enabled.
- In foundation repos, add `"notebooks/**/*.py" = ["B018"]` under `[tool.ruff.lint.per-file-ignores]` for display expressions.

```bash
marimo edit --watch notebook.py
```

### 2. Check strictly before fixing

- Run `marimo check --strict` (fails on warnings), scope `--fix` to the target file, inspect the diff, re-run `--strict`, and avoid `--unsafe-fixes` without review.

```bash
marimo check --strict notebook.py
# optional targeted fix:
marimo check --fix notebook.py && marimo check --strict notebook.py
```

### 3. Export deliberately

- Remember `marimo export html` executes cells (source and outputs may carry private data) and `marimo run` executes Python server-side.

## Agent Pairing (`marimo pair`, `0.26.0+`)

- Native `marimo pair` replaces `curl`/`jq` wrapper scripts (`marimo pair --help` lists installed flags, `--url <URL>` scopes discovery, commands return JSON with a `next` recovery command, and headless servers have no session until opened in a browser).
- Never edit a paired notebook `.py` file directly on disk (use `marimo._code_mode` instead), keep tokens in private files (`--token-password-file`, `--token-file`, or `MARIMO_TOKEN`, never CLI args), treat server logs as sensitive, and use `--no-token` only for isolated local work.
- Require task authority before pairing (executes kernel code) or `ctx.packages.add` (mutates dependencies), and keep optional edit hooks read-only (`marimo check --strict --ignore-scripts "<edited-file>"`) so `--fix` never loops.

```bash
marimo pair list
marimo pair execute --notebook <ID> --code '<expr>'   # or --file -
```

## Official Skills

- Review upstream `marimo-team/skills` per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) (`marimo-team/marimo-pair` is superseded by `marimo pair`), and verify Pyodide package support before proposing `marimo export html-wasm`.

## Documentation

- [marimo docs](https://docs.marimo.io)
- [Agent pairing](https://docs.marimo.io/guides/generate_with_ai/marimo_pair/)
- [marimo releases](https://github.com/marimo-team/marimo/releases)
- Companion skills: [foundation](../../python/references/foundation/GUIDE.md), [project-setup](../../agent-harnesses/references/project-setup.md), [sql](../../sql/SKILL.md).
