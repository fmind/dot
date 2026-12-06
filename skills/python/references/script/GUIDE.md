---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# PEP 723 Standalone Python Scripts

Single-file CLIs with inline `# /// script` metadata executed via `uv run --script`. Declare only needed proven packages in `dependencies` (empty `[]` gives instant startup). Promote to [foundation](../foundation/GUIDE.md) past ~200 lines or a second module, and keep agent scratch scripts in `.agents/tmp/`.

## Workflow

1. **Template**: start from [script.py](templates/script.py) (`#!/usr/bin/env -S uv run --quiet --script`, `requires-python`, `dependencies`), adding lower bounds only when needed. Multi-command toolboxes use [argparse bootstrap](../argparse/references/bootstrap.md).
1. **CLI & output**: parse with `argparse` (`metavar`, validating `type`, eager `-h`/`--help` and `--version`) per [CLI defaults](../argparse/GUIDE.md#defaults-for-new-clis). Emit results on stdout and diagnostics on stderr as literal text (if Rich is added, disable markup, highlighting, and emoji on consoles).
1. **Sanitized errors**: keep usage errors in the parser (exit `2`). Catch operational failures, print specific redacted recovery advice to stderr, and `raise SystemExit(1) from error` (no raw exception strings/tracebacks by default, and `--verbose` adds progress only).
1. **Run, lock, & audit**: execute via `chmod +x script.py && ./script.py input.txt` or `uv run script.py input.txt`. Lock durable scripts with `uv lock --script script.py` (creates a sibling `script.py.lock` to commit alongside the script), run with `uv run --locked --script script.py`, and scan via `uv audit --preview-features audit-command --locked --script script.py` (schedule externally via [scheduled-jobs](../../../dot-cli/references/scheduled-jobs/GUIDE.md)).
1. **Lint, type-check, & test**: run `ruff check script.py`, `UV_MALWARE_CHECK=1 uv sync --preview-features malware-check --script script.py`, and `ty check --python "$(uv python find --script script.py)" script.py`, then test `--help`/`--version` without inputs, exit `2` usage errors, stream separation, bracketed paths, and redacted errors.

## Gotchas

- **Python `3.15` lazy imports & Ruff**: prefer `__lazy_modules__ = ["pkg"]` to cut script startup (~7x faster on `3.15+`, valid on `3.14`, passes `ruff check` with zero flags). Ruff ignores PEP 723 `# requires-python = ">=3.15"`, so PEP 810 `lazy import pkg` requires `ruff check --target-version py315 script.py`.
- **Multi-script repos**: when a repository maintains multiple PEP 723 scripts alongside `pytest` and `ty`, mirror their dependency union in `[dependency-groups]` `scripts = [...]` + `dev = [..., { include-group = "scripts" }]` (plus `[tool.uv] package = false` for scripts-only repos) so `ty` and `pytest` resolve imports from one locked environment.
- **`uv run` flag & untrusted-cwd isolation**: `-s`, `--script`, and `--gui-script` are boolean flags (not `--script=<path>`), so options before the script path still parse as `uv` flags (use `--` to end `uv` option parsing). In hooks or untrusted working directories, `uv run --script` still reads `cwd/uv.toml` unless isolated with `--no-config` or an explicit trusted `--config-file`, and avoid `--active` (which inherits `VIRTUAL_ENV` even under `--no-config`).

## Documentation

- [PEP 723](https://peps.python.org/pep-0723/) · [uv scripts](https://docs.astral.sh/uv/guides/scripts/) · [argparse](https://docs.python.org/3/library/argparse.html) · [uv releases](https://github.com/astral-sh/uv/releases) · Companions: [craft](../craft/GUIDE.md), [foundation](../foundation/GUIDE.md), [argparse](../argparse/GUIDE.md).
