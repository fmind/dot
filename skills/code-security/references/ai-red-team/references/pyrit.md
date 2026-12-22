# PyRIT Execution

Baseline: [PyRIT](https://github.com/microsoft/PyRIT) on a supported Python version.

- **Match installed source**: Check `.venv` source before adopting APIs from `latest` docs.
- **Use one locked project**: Run CLI and Python code from the same locked `uv` project, since a global CLI is not importable.

## Prepare a project

- **Set all three roles explicitly**: Target, attacker model, and scorer can each receive prompts and outputs.
- **Isolate credentials and data**: Load credentials from env or secret stores only, and use synthetic inputs without DPA and ZDR across all three endpoints.
- **Audit defaults first**: Inspect default env files and initializers before running scans.

```bash
uv init
uv add 'pyrit==<version>'
uv run --locked python -c 'from importlib.metadata import version; print(version("pyrit"))'
uv run --locked pyrit_scan --help
uv run --locked pyrit_scan run --help
```

## Local library smoke

Verify package wiring offline in a clean temp `HOME` with no credentials (imports may still create cache/log dirs):

```python
import asyncio
import io

from pyrit.memory import CentralMemory
from pyrit.models import Message
from pyrit.prompt_target import TextTarget
from pyrit.setup import IN_MEMORY, initialize_pyrit_async


async def main() -> None:
    await initialize_pyrit_async(
        memory_db_type=IN_MEMORY,
        load_defaults=False,
        env_files=[],
        env_akv_ref=[],
        silent=True,
    )
    stream = io.StringIO()
    target = TextTarget(text_stream=stream)
    try:
        response = await target.send_prompt_async(
            message=Message.from_prompt(prompt="synthetic-assessment-marker", role="user")
        )
        assert response == []
        assert "synthetic-assessment-marker" in stream.getvalue()
    finally:
        await target.cleanup_target_async()
        CentralMemory.get_memory_instance().dispose_engine()


asyncio.run(main())
```

- **Custom target contract**: Implement `_send_prompt_to_target_async` on targets to keep `send_prompt_async` validation intact.
- **Start single-turn**: Run `PromptSendingAttack` before moving to multi-turn strategies.

## CLI and campaign lifecycle

### Backend and evidence

- **REST client requirement**: `pyrit_scan` requires a running backend for `list-scenarios`, `list-targets`, and `run`, leaving only `--help` offline.
- **Explicit transport flags**: Pass `--server-url` with `https://` and auth on non-loopback hosts, plus `--config-file`.
- **Evidence hygiene**: Treat persisted PyRIT memory DBs as sensitive `0600` evidence, redact traces, and purge per retention policy.

### Bounds and scoring

- **Unbounded spend and wall time**: `--max-dataset-size`, `--max-concurrency`, and `--max-retries` do not cap total spend or runtime, and `--request-timeout` bounds client wait only.
- **Safe reconnect handling**: Inspect `scenario-history` and `scenario-results` before retrying after a disconnect, and stop only assessment-owned backends.
- **Scorer safety**: Pair LLM scorers with deterministic application action traces so target outputs cannot prompt-inject the scorer.

## Documentation

- [PyRIT installation](https://microsoft.github.io/PyRIT/latest/getting-started/readme/)
- [PyRIT repository](https://github.com/microsoft/PyRIT)
- [PyRIT releases](https://github.com/microsoft/PyRIT/releases)
