---
name: langgraph
description: "Guardrails for LangGraph and LangChain checkpoints, interrupts, middleware, and official skills."
---

# LangGraph & LangChain Guardrails

Secondary Python tier for durable checkpoints, HITL interrupts, or cyclical non-Google graphs ([Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api), [checkpointers](https://docs.langchain.com/oss/python/langgraph/checkpointers)).

Prefer `langchain`'s `create_agent` with built-in middleware over custom wrappers, and use `langchain.mcp` (never `langchain-mcp-adapters`) per [mcp](mcp/GUIDE.md).

## Guardrails

- **No in-memory persistence in prod**: Keep `InMemorySaver` strictly to tests, isolate `thread_id` per user, and keep secrets out of durable checkpoints.
- **Idempotent interrupts**: Pair `interrupt()` with `Command(resume=...)` in fixed order, keeping prior side effects idempotent since resume replays nodes.
- **Shutdown and streaming**: Drain with `RunControl()`, prefer `stream()`/`astream()` (`stream_mode`) or `astream_events(..., version="v2")`.
- **Streamed tool calls**: Merge streamed `tool_calls` chunks before validating schemas.
- **Legacy and strict checks**: Replace pre-v1 `create_react_agent`, validate string MCP targets as `http(s)`, and use Pydantic or `@dataclass` state for `ty`.
- **Test filters**: Under `filterwarnings = ["error"]`, scope `langsmith`'s deprecated `asyncio.iscoroutinefunction` filter narrowly.
- **Linux wheels**: Avoid `--only-binary :all:` on Linux `aarch64`.
- **Upstream skills**: Vet project-scoped [langchain-skills](https://github.com/langchain-ai/langchain-skills) (`langgraph-fundamentals`, `langgraph-persistence`, `langgraph-human-in-the-loop`) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
