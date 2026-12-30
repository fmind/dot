---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# Standalone Python Scripts (PEP 723)

Use single-file PEP 723 scripts for quick Python data/automation tasks that outgrow shell without warranting a full package ([uv scripts](https://docs.astral.sh/uv/guides/scripts/)).

For personal CLIs and operational helpers, prefer Go per [fmind-repositories](../../fmind-repositories/SKILL.md).

## Workflow

### 1. Start from the template

- Copy [script.py](../templates/script.py) (`chmod +x` if invoked directly) and keep `dependencies = []` unless external packages genuinely earn their keep.
- Keep `requires-python` on the latest stable Python release (matching the target host or customer environment).

```bash
uv run --script <script.py> --help
```

### 2. Lock dependencies when adding third-party packages

- Add deps with `UV_MALWARE_CHECK=1 uv add --script <script.py> <pkg>` and lock with `uv lock --script <script.py>`.
- Run reproducibly with `uv run --locked --script <script.py>`.
- Apply [engineering/cli-contracts](../../engineering/references/cli-contracts.md) for exits (`0`/`1`/`2`/`130`), `BrokenPipeError`, and secret-free error messages.
- Graduate to a package via [foundation/bootstrap](foundation/bootstrap.md) once the script exceeds `~200` lines or needs a test suite.
