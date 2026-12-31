---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# Standalone Python Scripts (PEP 723)

Use single-file PEP 723 scripts for quick Python data/automation tasks that outgrow shell without warranting a full package ([uv scripts](https://docs.astral.sh/uv/guides/scripts/)).

For personal CLIs and operational helpers, prefer Go per [github/bootstrap](../../github/references/bootstrap.md#stack-defaults--scale-compass).

## Workflow

### 1. Author a minimal PEP 723 header and pipe-safe exit

- Keep `dependencies = []` unless external packages genuinely earn their keep, mark executable (`chmod +x`) if invoked directly, and pin `requires-python` to the latest stable Python release (or customer target).
- Follow [engineering/cli-contracts](../../engineering/references/cli-contracts.md) for exit codes (`0`/`1`/`2`/`130`) and redirect `stdout` to `os.devnull` on `BrokenPipeError` so Python's shutdown flush never prints `BrokenPipeError` noise.

```python
#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=<python_major_minor>"
# dependencies = []
# ///
```

```python
except BrokenPipeError:
    if sys.stdout is not None and sys.stdout is sys.__stdout__:
        with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
            os.dup2(devnull.fileno(), sys.stdout.fileno())
    return 0
```

```bash
uv run --script <script.py> --help
```

### 2. Lock dependencies when adding third-party packages

- Add deps with `UV_MALWARE_CHECK=1 uv add --script <script.py> <pkg>`, lock with `uv lock --script <script.py>`, and run reproducibly with `uv run --locked --script <script.py>`.
- Graduate to a package via [foundation](foundation.md#bootstrap) once the script exceeds `~200` lines or needs a test suite.
