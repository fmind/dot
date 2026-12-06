---
name: langgraph
description: "Build durable LangGraph workflows, checkpoints, streaming, and interrupts."
---

# LangGraph

Hand-write `StateGraph` topology only beyond a tool loop (pre-routing classification, parallel fan-out, deterministic steps between LLM calls). [langchain](langchain.md)'s `create_agent` already compiles a graph usable as a `StateGraph` node with middleware intact.

## Workflow

1. **Choose persistence**: keep `InMemorySaver` to tests. Install `'langgraph>=1.2.24'` plus `langgraph-checkpoint-sqlite`, `-postgres` (call `.setup()` for schema migrations and keep `thread_id` <255 chars), or `-mongodb`. Isolate threads per user and test resume across a process restart.
1. **Set durability per run**: `durability="sync"` for critical writes, `"async"` by default, `"exit"` only when crash loss of intermediate steps is acceptable.
1. **Interrupt safely**: pair `interrupt()` with `Command(resume=...)` (`langgraph.types`) on the same thread. Resuming replays the node from start, so keep prior side effects idempotent.
1. **Declare node policies on `add_node`**: use `retry_policy=RetryPolicy(...)`, `timeout=TimeoutPolicy(run_timeout=..., idle_timeout=...)` (async nodes only, raising `ValueError` on sync nodes and retriable `NodeTimeoutError` on timeout), and `error_handler=` (parameter typed `NodeError` with `.error` attribute returning a `Command`) instead of per-node `try/except`.
1. **Drain on shutdown**: pass `control=RunControl()` (`langgraph.runtime`), call `request_drain()` on SIGTERM (stops after the superstep with `GraphDrained`), and resume via `invoke(None, config)`.
1. **Stream with `stream_mode`**: prefer `stream()` / `astream()` with `stream_mode` (works uniformly on local `Pregel` and `RemoteGraph`) or local `astream_events(..., version="v2")`. Do not adopt `version="v3"` (`langchain-core>=1.8.5` deprecated `v3` in docs, and `astream_events(..., version="v3")` returns `Awaitable[AsyncGraphRunStream]`, not an async iterator).

## Gotchas

- **Python 3.14+ `pytest -W error` crash**: `langsmith` calls deprecated `asyncio.iscoroutinefunction`, crashing `pytest` at startup under `filterwarnings = ["error"]` (disabling `-p no:langsmith_plugin` is not enough). Add `"ignore:'asyncio.iscoroutinefunction' is deprecated:DeprecationWarning:langsmith\\._internal\\._beta_decorator"` after `"error"` in `pyproject.toml`.
- **`ty` and Python 3.15 rough edges**: use Pydantic `BaseModel` or `@dataclass` for `StateGraph` state (`TypedDict` fails `ty` against `StateLike`). `add_node(..., error_handler=...)` needs `# ty: ignore[invalid-argument-type]`. Python 3.15 on Linux `aarch64` compiles `zstandard` from sdist, so avoid `--only-binary :all:` which silently backtracks `langsmith`.
- **Never catch `interrupt()` broadly**: bare `except` blocks swallow the pause exception.
- **Keep `interrupt()` order fixed**: resume answers match by call index inside a node, so conditional or reordered `interrupt()` calls misroute values.
- **Treat checkpoints as durable data**: prompts, outputs, and anything in state persist across deploys. Keep secrets out of state, enforce access/retention, and rehearse state-schema migrations on copied checkpoints.

## Official Skills

Upstream: [langchain-ai/langchain-skills](https://github.com/langchain-ai/langchain-skills) (`langgraph-fundamentals`, `langgraph-persistence`, `langgraph-human-in-the-loop`, plus `langgraph-cli` when needed). Vet per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api) · [Checkpointers](https://docs.langchain.com/oss/python/langgraph/checkpointers) · [Interrupts](https://docs.langchain.com/oss/python/langgraph/interrupts) · [Fault tolerance](https://docs.langchain.com/oss/python/langgraph/fault-tolerance) · [Event streaming](https://docs.langchain.com/oss/python/langgraph/event-streaming)
- Releases: [changelog](https://docs.langchain.com/oss/python/releases/changelog) · [GitHub releases](https://github.com/langchain-ai/langgraph/releases)
- Live docs MCP: `https://docs.langchain.com/mcp`.
- Companion skills: [async](../../python/references/async.md), [observability](../../python/references/observability.md).
