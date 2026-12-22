---
name: langgraph
description: "Build durable LangGraph workflows, checkpoints, streaming, and interrupts."
---

# LangGraph

Hand-write `StateGraph` topology only beyond a tool loop (pre-routing classification, parallel fan-out, deterministic steps between LLM calls).

[langchain](langchain.md)'s `create_agent` compiles a graph usable as a `StateGraph` node with middleware intact.

## Workflow

### 1. Choose persistence and durability

- Keep `InMemorySaver` strictly to tests, installing `langgraph` plus `langgraph-checkpoint-sqlite`, `-postgres` (call `.setup()` and keep `thread_id` < 255 chars), or `-mongodb`.
- Isolate threads per user and test resume across a process restart.
- Set durability per run: `durability="sync"` for critical writes, `"async"` by default, and `"exit"` only when crash loss of intermediate steps is acceptable.

### 2. Interrupt safely and declare node policies

- Pair `interrupt()` with `Command(resume=...)` (`langgraph.types`) on the same thread, keeping prior side effects idempotent because resuming replays the node from start.
- Declare `retry_policy=RetryPolicy(...)` and `timeout=TimeoutPolicy(run_timeout=..., idle_timeout=...)` on async `add_node` calls (sync raises `ValueError`, timeout raises retriable `NodeTimeoutError`).
- Avoid deprecated `step_timeout` on `invoke()`/`stream()`, and handle failures with `error_handler=` (parameter typed `NodeError` with `.error`, returning a `Command`) instead of per-node `try/except`.

### 3. Drain cleanly on shutdown and stream events

- Pass `control=RunControl()` (`langgraph.runtime`), call `request_drain()` on SIGTERM (stops after the superstep with `GraphDrained`), and resume via `invoke(None, config)`.
- Prefer `stream()` or `astream()` with `stream_mode` (works on local `Pregel` and `RemoteGraph`) or local `astream_events(..., version="v2")`.
- Skip `version="v3"`, since `langchain-core` deprecated it in docs and `astream_events(..., version="v3")` returns `Awaitable[AsyncGraphRunStream]` rather than an async iterator.

## Gotchas

### Tooling and builds

- **Older `langsmith` `pytest -W error` crash**: Older pins call deprecated `asyncio.iscoroutinefunction` and crash pytest at startup under `filterwarnings = ["error"]` (even with `-p no:langsmith_plugin`).
- **Scope the `langsmith` filter**: Add `"ignore:'asyncio.iscoroutinefunction' is deprecated:DeprecationWarning:langsmith\\._internal\\._beta_decorator"` after `"error"` in `pyproject.toml` on affected pins.
- **`ty` state and handler workarounds**: Use Pydantic `BaseModel` or `@dataclass` for `StateGraph` state (`TypedDict` fails `ty` against `StateLike`), and mark `add_node(..., error_handler=...)` with `# ty: ignore[invalid-argument-type]`.
- **Linux `aarch64` builds**: Avoid `--only-binary :all:`, which skips `zstandard` sdist builds and backtracks `langsmith`.

### Interrupts and checkpoints

- **Interrupt handling**: Never catch `interrupt()` broadly with bare `except`, and keep `interrupt()` call order fixed inside a node because resume answers match by call index.
- **Checkpoints are durable data**: Prompts, outputs, and state persist across deploys, so keep secrets out of state, enforce access and retention, and rehearse schema migrations on copies.

## Official Skills

- [langchain-ai/langchain-skills](https://github.com/langchain-ai/langchain-skills) (`langgraph-fundamentals`, `langgraph-persistence`, `langgraph-human-in-the-loop`, optional `langgraph-cli`), vetted per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)
- [Checkpointers](https://docs.langchain.com/oss/python/langgraph/checkpointers)
- [Interrupts](https://docs.langchain.com/oss/python/langgraph/interrupts)
- [Fault tolerance](https://docs.langchain.com/oss/python/langgraph/fault-tolerance)
- [Event streaming](https://docs.langchain.com/oss/python/langgraph/event-streaming)
- [Changelog](https://docs.langchain.com/oss/python/releases/changelog)
- [GitHub releases](https://github.com/langchain-ai/langgraph/releases)
- [Live docs & MCP](https://docs.langchain.com/use-these-docs)
- [async](../../python/references/async.md)
- [observability](../../python/references/observability.md)
