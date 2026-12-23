---
name: langchain
description: "Use LangChain create_agent, middleware, and MCP tools in LangGraph."
---

# LangChain

Use LangChain only as [langgraph](langgraph.md) building blocks, since `create_agent` compiles a middleware-shaped LangGraph.

For filesystem planning and subagents, evaluate [Deep Agents](https://docs.langchain.com/oss/python/deepagents/overview) before writing custom loops.

## Workflow

### 1. Assemble `create_agent`

- Install `'langchain>=1'` plus required provider packages per [agent-frameworks](../SKILL.md#workflow).
- Find classic chains, retrievers, indexing, `hub`, and `langchain-community` re-exports in `langchain-classic` (`langchain_classic`).
- Call `from langchain.agents import create_agent` with `"provider:model"`, `state_schema=` (`AgentState`), and `context_schema=` (read via `runtime.context`).

### 2. Contract structured output

- Pass `response_format=` (`ToolStrategy` or `ProviderStrategy` from `langchain.agents.structured_output`).
- Read `result["structured_response"]` and test `StructuredOutputValidationError` and `MultipleStructuredOutputsError`.

### 3. Prefer built-in middleware

- Use `langchain.agents.middleware` retry, error, fallback, call-limit, summarization, and PII middleware instead of custom wrappers.
- Add `HumanInTheLoopMiddleware(interrupt_on={"tool_name": True}, interrupt_mode="per_call")` for schema-checked pauses.
- Type mixed middleware lists as `Sequence[AgentMiddleware[Any, Any]]` for `ty`, and review `langchain_core.decisions` and `ModelRouterMiddleware`.

### 4. Attach MCP tools and test deterministically

- Install `'langchain[mcp]>=1'` and keep `MCPAdapter` inside `async with` ([mcp](mcp/GUIDE.md) owns servers and clients).
- Drive `GenericFakeChatModel` with `InMemorySaver`, subclassing `bind_tools` to return `self` per test instance.
- Add the `langsmith` warning filter from [langgraph](langgraph.md#gotchas) under `filterwarnings = ["error"]`.

## Gotchas

### Agent migration and streaming

- **Use `create_agent`**: Replace pre-v1 `create_react_agent` calls and audit adjacent imports.
- **Accumulate streaming `tool_calls`**: `message.tool_calls` streams partial chunks, so merge chunks before validating or executing calls.

### MCP integration

- **Scope beta warnings**: Filter `LangChainBetaWarning` narrowly under `filterwarnings = ["error"]`.
- **Replace `langchain-mcp-adapters`**: `langchain.mcp` replaces it and pulls heavy `fastmcp` (`httpx` plus `httpx2`), so never mix both.
- **Bridge elicitation**: `langchain.mcp.elicitation` bridges server prompts into LangGraph `interrupt()`.
- **Validate string targets**: Require `http(s)` URLs since FastMCP treats bare strings as local paths first.

## Official Skills

- Vet [langchain-ai/langchain-skills](https://github.com/langchain-ai/langchain-skills) per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Agents](https://docs.langchain.com/oss/python/langchain/agents)
- [Middleware](https://docs.langchain.com/oss/python/langchain/middleware/overview)
- [MCP](https://docs.langchain.com/oss/python/langchain/mcp)
- [evaluation](evaluation/GUIDE.md)
