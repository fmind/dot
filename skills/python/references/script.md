---
name: script
description: "Build standalone PEP 723 single-file Python scripts run via uv run."
---

# Standalone Python Scripts (PEP 723)

Use single-file PEP 723 scripts for quick Python data/automation tasks that outgrow shell without warranting a full package ([uv scripts](https://docs.astral.sh/uv/guides/scripts/)).

For personal CLIs and operational helpers, prefer Go per [fmind-repositories](../../fmind-repositories/SKILL.md).

## Workflow

### 1. Author a minimal PEP 723 header and exit wrapper

- Keep `dependencies = []` unless external packages genuinely earn their keep, mark executable (`chmod +x`) if invoked directly, and pin `requires-python` to the latest stable Python release (or customer target).

```python
#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.15"
# dependencies = []
# ///
"""Concise script summary."""

import contextlib
import os
import sys
from pathlib import Path


def main() -> int:
    try:
        # ... run workflow ...
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except OSError as error:
        sys.stderr.write(f"Error: I/O failure ({type(error).__name__}).\n")
        return 1
    except Exception:
        sys.stderr.write("Error: Processing failed. Check inputs and retry.\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
```

```bash
uv run --script <script.py> --help
```

### 2. Lock dependencies when adding third-party packages

- Add deps with `UV_MALWARE_CHECK=1 uv add --script <script.py> <pkg>` and lock with `uv lock --script <script.py>`.
- Run reproducibly with `uv run --locked --script <script.py>`.
- Apply [engineering/cli-contracts](../../engineering/references/cli-contracts.md) for exits (`0`/`1`/`2`/`130`), `BrokenPipeError`, and secret-free error messages.
- Graduate to a package via [foundation/bootstrap](foundation/bootstrap.md) once the script exceeds `~200` lines or needs a test suite.
