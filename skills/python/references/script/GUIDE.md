---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# PEP 723 Standalone Python Scripts

Build single-file CLIs with inline `# /// script` metadata executed via `uv run --script`.

Declare only proven dependencies (empty `[]` gives instant startup), promote to [foundation](../foundation/GUIDE.md) past ~200 lines or a second module, and keep scratch scripts in `.agents/tmp/`.

## Workflow

### 1. Start from the template

- Start from [script.py](templates/script.py) with `#!/usr/bin/env -S uv run --quiet --script`, `requires-python`, and `dependencies`, adding lower bounds only when needed.
- Use [argparse](../argparse/GUIDE.md#1-bootstrap-the-package-or-script) for multi-command toolboxes.

### 2. Design CLI and output streams

- Parse arguments with `argparse` using `metavar`, validating `type`, and eager `-h`/`--help` and `--version` per [CLI defaults](../argparse/GUIDE.md#defaults-for-new-clis).
- Emit results on stdout and diagnostics on stderr as literal text, disabling markup, highlighting, and emoji if Rich is added.

### 3. Handle errors cleanly

- Keep usage errors inside the parser (exit `2`).
- Catch operational failures, print specific redacted recovery advice to stderr, and `raise SystemExit(1) from error`.
- Never dump raw exception strings or tracebacks by default, and restrict `--verbose` to progress output.

### 4. Run, lock, and audit

- Make executable scripts runnable via `chmod +x script.py`, or invoke directly through `uv run`.
- Lock durable scripts with a committed sibling `script.py.lock` and run `uv audit` with preview flags from [foundation#uv](../foundation/GUIDE.md#uv).

```bash
uv run script.py input.txt
# Lock and audit durable scripts:
uv lock --script script.py
uv run --locked --script script.py input.txt
uv audit --locked --script script.py
```

### 5. Lint, type-check, and test

- Run Ruff with `--target-version`, malware-checked sync per [foundation#uv](../foundation/GUIDE.md#uv), and strict ty type-checking.
- Test `--help` and `--version` without inputs, exit `2` usage errors, stream separation, bracketed paths, and redacted errors.

```bash
ruff check --target-version py<major><minor> script.py
UV_MALWARE_CHECK=1 uv sync --script script.py
# ty resolves PEP 723 deps natively via project-manager.script = "uv":
ty check --config 'project-manager.script="uv"' script.py
```

## Gotchas

### Python syntax and repo layout

- **Lazy imports**: Use PEP 810 `lazy import pkg` only for heavy dependencies or cold branches, or `__lazy_modules__ = ["pkg"]` for older Python compatibility.
- **Ruff target version**: Pass `--target-version py<major><minor>` when linting scripts, since Ruff ignores PEP 723 `# requires-python`.
- **Multi-script ty config**: Set `[tool.ty.project-manager] script = "uv"` in `pyproject.toml` for PEP 723 checks.
- **Shared script deps**: Mirror the script dependency union in `[dependency-groups]` (`scripts` included in `dev`), and add `[tool.uv] package = false` only when pytest imports script modules directly.

### CLI invocation and isolation

- **`uv run` script flags**: `-s`, `--script`, and `--gui-script` are boolean flags (not `--script=<path>`), so end uv options with `--` before script flags.
- **Untrusted-cwd isolation**: Pass `--no-config` or a trusted `--config-file` so hooks ignore `cwd/uv.toml`, and avoid `--active` which inherits `VIRTUAL_ENV`.

## Documentation

- [PEP 723](https://peps.python.org/pep-0723/)
- [uv scripts](https://docs.astral.sh/uv/guides/scripts/)
- [uv releases](https://github.com/astral-sh/uv/releases)
- [argparse](https://docs.python.org/3/library/argparse.html)
- [craft](../craft/GUIDE.md)
- [foundation](../foundation/GUIDE.md)
- [argparse](../argparse/GUIDE.md)
