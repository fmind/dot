---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# PEP 723 Standalone Python Scripts

Build single-file CLIs with inline `# /// script` metadata run via `uv run --script`.

Promote to [foundation](../foundation/GUIDE.md) past ~200 lines or a second module, keeping scratch scripts in `.agents/tmp/`.

## Workflow

### 1. Start from the template and wire streams

- Start from [script.py](templates/script.py) with `#!/usr/bin/env -S uv run --quiet --no-project --script`, `requires-python`, and `dependencies` (empty `[]` gives instant startup).
- Parse with `argparse` (`metavar`, `type`, eager `-h`/`--help` and `--version`) per [CLI defaults](../argparse/GUIDE.md) and emit literal stdout/stderr text without Rich markup unless needed.
- Keep usage errors inside the parser (exit `2`).
- Catch operational failures, emit redacted recovery advice to stderr, and `raise SystemExit(1) from error`.

### 2. Run, lock, audit, and check

- Lock durable scripts with a committed sibling `script.py.lock` and audit with preview flags from [foundation#uv](../foundation/GUIDE.md#uv).
- Test `--help` and `--version` without inputs, exit `2` usage errors, stream separation, bracketed paths, and redacted errors.

```bash
uv lock --script script.py
uv run --locked --script script.py input.txt
uv audit --locked --script script.py
ruff check --target-version py<major><minor> script.py
UV_MALWARE_CHECK=1 uv sync --script script.py
ty check --config 'project-manager.script="uv"' script.py
```

## Gotchas

- **Lazy imports**: Defer heavy deps or cold branches per [lazy import](../language.md#modern-stdlib-and-syntax).
- **Ruff target version**: Pass `--target-version py<major><minor>` when linting scripts because Ruff ignores PEP 723 `# requires-python`.
- **Multi-script `ty` config**: Set `[tool.ty.project-manager] script = "uv"` in `pyproject.toml` for PEP 723 checks.
- **Shared script deps**: Mirror the script dependency union in `[dependency-groups]` (`scripts` inside `dev`).
- Add `[tool.uv] package = false` only when pytest imports script modules directly.
- **`uv run` boolean script flags**: `-s`, `--script`, and `--gui-script` are boolean flags (not `--script=<path>`), so end uv options with `--` before script flags.
- **Untrusted-cwd isolation**: Pass `--no-config` or a trusted `--config-file` so hooks ignore `cwd/uv.toml`, and avoid `--active` which inherits `VIRTUAL_ENV`.
