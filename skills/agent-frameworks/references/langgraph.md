---
name: langgraph
description: "Build durable LangGraph workflows, checkpoints, streaming, and interrupts."
---

# LangGraph

Hand-write `StateGraph` topology only beyond a tool loop (pre-routing classification, parallel fan-out, deterministic steps between LLM calls). [langchain](langchain.md)'s `create_agent` already compiles a graph usable as a `StateGraph` node with middleware intact.

## Workflow

### 1. Choose persistence and durability

- Keep `InMemorySaver` strictly to tests, installing `langgraph>=1.3` (Python `>=3.11`) plus `langgraph-checkpoint-sqlite`, `-postgres` (call `.setup()` for schema migrations and keep `thread_id` < 255 chars), or `-mongodb`. Isolate threads per user and test resume across a process restart.
- Set durability per run: `durability="sync"` for critical writes, `"async"` by default, and `"exit"` only when crash loss of intermediate steps is acceptable.

### 2. Interrupt safely and declare node policies

- Pair `interrupt()` with `Command(resume=...)` (`langgraph.types`) on the same thread, keeping prior side effects idempotent because resuming replays the node from start.
- Declare `retry_policy=RetryPolicy(...)` and `timeout=TimeoutPolicy(run_timeout=..., idle_timeout=...)` on `add_node` (async nodes only, raising `ValueError` on sync nodes and retriable `NodeTimeoutError` on timeout). Avoid deprecated `step_timeout` on `invoke()`/`stream()` (`1.3.4+`).
- Handle failures with `error_handler=` (parameter typed `NodeError` with `.error` attribute returning a `Command`) instead of per-node `try/except`.

### 3. Drain cleanly on shutdown and stream events

- Pass `control=RunControl()` (`langgraph.runtime`), call `request_drain()` on SIGTERM (stops after the superstep with `GraphDrained`), and resume via `invoke(None, config)`.
- Prefer `stream()` or `astream()` with `stream_mode` (works uniformly on local `Pregel` and `RemoteGraph`) or local `astream_events(..., version="v2")`.
- Do not adopt `version="v3"`, since `langchain-core>=1.8.5` deprecated `v3` in docs and `astream_events(..., version="v3")` returns `Awaitable[AsyncGraphRunStream]` rather than an async iterator.

## Gotchas

- **Older `langsmith` `pytest -W error` crash**: Older `langsmith` pins call deprecated `asyncio.iscoroutinefunction` and crash pytest at startup under `filterwarnings = ["error"]` (disabling `-p no:langsmith_plugin` is not enough). On affected pins, add `"ignore:'asyncio.iscoroutinefunction' is deprecated:DeprecationWarning:langsmith\\._internal\\._beta_decorator"` after `"error"` in `pyproject.toml`.
- **`ty` and Python 3.15 rough edges**: Use Pydantic `BaseModel` or `@dataclass` for `StateGraph` state (`TypedDict` fails ty against `StateLike`), annotate `add_node(..., error_handler=...)` with `# ty: ignore[invalid-argument-type]`, and avoid `--only-binary :all:` on Python 3.15 Linux `aarch64` (compiles `zstandard` from sdist and otherwise backtracks `langsmith`).
- **Interrupt handling**: Never catch `interrupt()` broadly with bare `except`, and keep `interrupt()` call order fixed inside a node because resume answers match by call index.
- **Checkpoints are durable data**: Prompts, outputs, and state persist across deploys, so keep secrets out of state, enforce access and retention, and rehearse schema migrations on copied checkpoints.

## Official Skills

- Upstream: [langchain-ai/langchain-skills](https://github.com/langchain-ai/langchain-skills) (`langgraph-fundamentals`, `langgraph-persistence`, `langgraph-human-in-the-loop`, plus `langgraph-cli` when needed), vetted per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)
- [Checkpointers](https://docs.langchain.com/oss/python/langgraph/checkpointers)
- [Interrupts](https://docs.langchain.com/oss/python/langgraph/interrupts)
- [Fault tolerance](https://docs.langchain.com/oss/python/langgraph/fault-tolerance)
- [Event streaming](https://docs.langchain.com/oss/python/langgraph/event-streaming)
- [Changelog](https://docs.langchain.com/oss/python/releases/changelog)
- [GitHub releases](https://github.com/langchain-ai/langgraph/releases)
- Live docs MCP: `https://docs.langchain.com/mcp`
- Companion skills: [async](../../python/references/async.md), [observability](../../python/references/observability.md).
