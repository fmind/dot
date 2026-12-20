---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# PEP 723 Standalone Python Scripts

Build single-file CLIs with inline `# /// script` metadata executed via `uv run --script`.

Declare only needed proven packages in `dependencies` (empty `[]` gives instant startup), promote to [foundation](../foundation/GUIDE.md) past ~200 lines or a second module, and keep agent scratch scripts in `.agents/tmp/`.

## Workflow

### 1. Start from the template

- Start from [script.py](templates/script.py) (`#!/usr/bin/env -S uv run --quiet --script`, `requires-python`, `dependencies`), adding lower bounds only when needed.
- Use [argparse bootstrap](../argparse/references/bootstrap.md) for multi-command toolboxes.

### 2. Design CLI and output streams

- Parse arguments with `argparse` (`metavar`, validating `type`, eager `-h`/`--help` and `--version`) per [CLI defaults](../argparse/GUIDE.md#defaults-for-new-clis).
- Emit results on stdout and diagnostics on stderr as literal text, disabling markup, highlighting, and emoji if Rich is added.

### 3. Handle errors cleanly

- Keep usage errors inside the parser (exit `2`).
- Catch operational failures, print specific redacted recovery advice to stderr, and `raise SystemExit(1) from error`.
- Never dump raw exception strings or tracebacks by default, and restrict `--verbose` to progress output.

### 4. Run, lock, and audit

- Execute via `chmod +x script.py && ./script.py input.txt` or `uv run script.py input.txt`.
- Lock durable scripts with `uv lock --script` (commit the sibling `script.py.lock`), run with `--locked`, and audit dependencies (schedule externally via [scheduled-jobs](../../../dot-cli/references/scheduled-jobs/GUIDE.md)).

```bash
uv run script.py input.txt
# lock and audit durable scripts:
uv lock --script script.py
uv run --locked --script script.py input.txt
uv audit --preview-features audit-command --locked --script script.py
```

### 5. Lint, type-check, and test

- Run Ruff, malware-checked dependency sync, and strict ty type-checking against the script's interpreter.
- Test `--help` and `--version` without inputs, exit `2` usage errors, stream separation, bracketed paths, and redacted errors.

```bash
ruff check script.py
UV_MALWARE_CHECK=1 uv sync --preview-features malware-check --script script.py
# ty 1.5+ resolves PEP 723 deps natively via project-manager.script = "uv":
ty check --config 'project-manager.script="uv"' script.py
```

## Gotchas

### Python syntax and repo layout

- **Python `3.15` lazy imports and Ruff**: Use PEP 810 `lazy import pkg` only for heavy dependencies or cold branches (`ruff check --target-version py315 script.py`, since Ruff ignores PEP 723 `# requires-python`), or `__lazy_modules__ = ["pkg"]` when supporting `3.14` and `3.15`.
- **Multi-script repos**: Set `[tool.ty.project-manager] script = "uv"` for PEP 723 checks; mirror the script dependency union in `[dependency-groups]` (`scripts = [...]` plus `dev = [..., { include-group = "scripts" }]`) and add `[tool.uv] package = false` only when `pytest` imports script modules directly.

### CLI invocation and isolation

- **`uv run` script flags**: `-s`, `--script`, and `--gui-script` are boolean flags (not `--script=<path>`), so options before the script path still parse as `uv` flags unless ended with `--`.
- **Untrusted-cwd isolation**: In hooks or untrusted directories, `uv run --script` still reads `cwd/uv.toml` unless isolated with `--no-config` or an explicit trusted `--config-file`, and avoid `--active` (which inherits `VIRTUAL_ENV` even under `--no-config`).

## Documentation

- [PEP 723](https://peps.python.org/pep-0723/)
- [uv scripts](https://docs.astral.sh/uv/guides/scripts/)
- [uv releases](https://github.com/astral-sh/uv/releases)
- [argparse](https://docs.python.org/3/library/argparse.html)
- Companion skills: [craft](../craft/GUIDE.md), [foundation](../foundation/GUIDE.md), [argparse](../argparse/GUIDE.md).
