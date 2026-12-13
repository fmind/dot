# PyRIT Execution

Baseline: [PyRIT 1.2.1](https://github.com/microsoft/PyRIT/tree/c7b5789d74433da9e66569f27ee569f8622a22f6) (Python `>=3.11,<3.15`). Check installed `.venv` source before adopting APIs from `latest` docs, and run CLI + Python code from the same locked `uv` project (a global CLI is not importable).

## Prepare a project

```bash
uv init --python 3.14
UV_MALWARE_CHECK=1 uv add --preview-features malware-check 'pyrit==1.2.1'
uv run --locked python -c 'from importlib.metadata import version; print(version("pyrit"))'
uv run --locked pyrit_scan --help
uv run --locked pyrit_scan run --help
```

Set target, attacker model, and scorer explicitly (all three can receive prompts/outputs). Load credentials from env/secret stores only, keep inputs synthetic-only (zero customer PII without DPA + ZDR across all three endpoints), and audit default env files and initializers before running.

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

Custom 1.2.x targets implement `_send_prompt_to_target_async` (keeping `send_prompt_async` validation intact). Start with single-turn `PromptSendingAttack` before multi-turn strategies.

## CLI and campaign lifecycle

- **REST client & backend**: `pyrit_scan` (1.2.1) requires a running backend for `list-scenarios`, `list-targets`, and `run` (only `--help` is offline). Pass explicit `--server-url` (`https://` + auth on any non-loopback host) and `--config-file`.
- **Evidence hygiene**: treat persisted PyRIT memory DBs as sensitive evidence (`0600` permissions, redact markers/traces, and purge per retention policy).
- **Bounds & retries**: `--max-dataset-size`, `--max-concurrency`, and `--max-retries` do not cap total spend or wall time (`--request-timeout` bounds client wait only). On disconnect, inspect `scenario-history` and `scenario-results` before retrying, and stop only assessment-owned backends.
- **Scorer safety**: pair LLM scorers with deterministic application action traces so untrusted target outputs cannot prompt-inject the scorer.

Sources: [installation](https://microsoft.github.io/PyRIT/latest/getting-started/readme/) · [CLI](https://github.com/microsoft/PyRIT/blob/c7b5789d74433da9e66569f27ee569f8622a22f6/pyrit/cli/pyrit_scan.py) · [initialization](https://github.com/microsoft/PyRIT/blob/c7b5789d74433da9e66569f27ee569f8622a22f6/pyrit/setup/initialization.py) · [target contract](https://github.com/microsoft/PyRIT/blob/c7b5789d74433da9e66569f27ee569f8622a22f6/pyrit/prompt_target/common/prompt_target.py).
