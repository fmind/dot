# PyRIT Execution

Run CLI and Python code from one locked `uv` project (a global CLI is not importable), and check `.venv` source before adopting APIs from `latest` docs.

## Prepare & Smoke Test

- Set target, attacker model, and scorer explicitly because all three receive prompts and outputs.
- Use synthetic inputs without DPA and ZDR across all three endpoints, loading credentials from env or secret stores only.
- Audit default env files and initializers before running scans, then verify offline wiring in a clean temp `HOME` with `load_defaults=False`:

```python
import asyncio, io
from pyrit.memory import CentralMemory
from pyrit.models import Message
from pyrit.prompt_target import TextTarget
from pyrit.setup import IN_MEMORY, initialize_pyrit_async

async def main() -> None:
    await initialize_pyrit_async(memory_db_type=IN_MEMORY, load_defaults=False, env_files=[], env_akv_ref=[], silent=True)
    stream = io.StringIO()
    target = TextTarget(text_stream=stream)
    try:
        response = await target.send_prompt_async(message=Message.from_prompt(prompt="synthetic-assessment-marker", role="user"))
        assert response == [] and "synthetic-assessment-marker" in stream.getvalue()
    finally:
        await target.cleanup_target_async()
        CentralMemory.get_memory_instance().dispose_engine()

asyncio.run(main())
```

- **Custom target contract**: Implement `_send_prompt_to_target_async` on targets to keep `send_prompt_async` validation intact.
- **Start single-turn**: Run `PromptSendingAttack` before moving to multi-turn strategies.

## Campaign Lifecycle & Gotchas

- **REST backend requirement**: `pyrit_scan` requires a running backend for `list-scenarios`, `list-targets`, and `run`, leaving only `--help` offline.
- **Explicit transport**: Pass `--server-url` (`https://` plus auth on non-loopback hosts) and `--config-file`.
- **Evidence hygiene**: Treat persisted PyRIT memory DBs as `0600` evidence, redact traces, and purge per retention policy.
- **Unbounded spend and time**: `--max-dataset-size`, `--max-concurrency`, and `--max-retries` do not cap spend or runtime (`--request-timeout` bounds client wait only).
- **Safe reconnects**: Inspect `scenario-history` and `scenario-results` before retrying after a disconnect, and stop only assessment-owned backends.
- **Scorer safety**: Pair LLM scorers with deterministic application action traces so target outputs cannot prompt-inject the scorer.
