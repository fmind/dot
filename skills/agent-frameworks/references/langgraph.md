---
name: langgraph
description: "Guardrails for LangGraph and LangChain checkpoints, interrupts, middleware, and official skills."
---

# LangGraph & LangChain Guardrails

Secondary Python framework tier for durable checkpoints, HITL interrupts, or cyclical non-Google graphs.

Prefer `langchain`'s `create_agent` with built-in middleware over custom wrappers, and use `langchain.mcp` (never `langchain-mcp-adapters`) per [mcp](mcp/GUIDE.md).

## Guardrails

- **No in-memory persistence in prod**: Keep `InMemorySaver` strictly to tests, isolate `thread_id` per user, and keep secrets out of durable checkpoints.
- **Idempotent interrupts**: Pair `interrupt()` with `Command(resume=...)` in fixed call order and make prior side effects idempotent because resume replays nodes from start.
- **Shutdown and streaming**: Drain cleanly with `RunControl()`, prefer `stream()`/`astream()` with `stream_mode` or `astream_events(..., version="v2")`, and merge streamed `tool_calls` chunks before validating.
- **Legacy and strict checks**: Replace pre-v1 `create_react_agent`, validate string MCP targets as `http(s)`, and use Pydantic or `@dataclass` state for `ty`.
- **Test filters**: Under `filterwarnings = ["error"]`, scope `langsmith`'s deprecated `asyncio.iscoroutinefunction` filter narrowly and avoid `--only-binary :all:` on Linux `aarch64`.

## Official Skills

- Vet project-scoped [langchain-ai/langchain-skills](https://github.com/langchain-ai/langchain-skills) (`langgraph-fundamentals`, `langgraph-persistence`, `langgraph-human-in-the-loop`, optional `langgraph-cli`) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [LangGraph Graph API](https://docs.langchain.com/oss/python/langgraph/graph-api)
- [Checkpointers](https://docs.langchain.com/oss/python/langgraph/checkpointers)
- [LangChain Agents](https://docs.langchain.com/oss/python/langchain/agents)
- [LangChain MCP](https://docs.langchain.com/oss/python/langchain/mcp)
