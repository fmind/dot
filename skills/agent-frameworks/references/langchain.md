---
name: langchain
description: "Use LangChain create_agent, middleware, and MCP tools in LangGraph."
---

# LangChain

Use LangChain only as [langgraph](langgraph.md) building blocks, since `create_agent` compiles a middleware-shaped LangGraph.

For filesystem planning and subagents, evaluate [Deep Agents](https://docs.langchain.com/oss/python/deepagents/overview) before writing custom loops.

## Workflow

### 1. Pin v1 and assemble `create_agent`

- Install `'langchain>=1'` plus required provider packages per [agent-frameworks](../SKILL.md#workflow), checking the [changelog](https://docs.langchain.com/oss/python/releases/changelog).
- Find legacy chains, retrievers, indexing, `hub`, and `langchain-community` re-exports in `langchain-classic` (`langchain_classic`).
- Call `from langchain.agents import create_agent` with `"provider:model"`, `state_schema=` (`AgentState` subclass), and `context_schema=` (read via `runtime.context`, not the prompt).

### 2. Contract structured output

- Pass `response_format=` (`ToolStrategy` or `ProviderStrategy` from `langchain.agents.structured_output`), read `result["structured_response"]`, and test `StructuredOutputValidationError` and `MultipleStructuredOutputsError`.

### 3. Prefer built-in middleware

- Use `langchain.agents.middleware` (`ModelRetryMiddleware`, `ToolRetryMiddleware`, `ToolErrorMiddleware`, `ModelFallbackMiddleware`, `ModelCallLimitMiddleware`, `ToolCallLimitMiddleware`, `SummarizationMiddleware`, `PIIMiddleware`).
- Add `HumanInTheLoopMiddleware(interrupt_on={"tool_name": True}, interrupt_mode="per_call")` for schema-checked per-call pauses.
- Review `langchain_core.decisions`, `ModelRouterMiddleware`, and `AutoModeMiddleware`, typing mixed middleware lists as `Sequence[AgentMiddleware[Any, Any]]` for `ty`.

### 4. Attach MCP tools and test deterministically

- Install `'langchain[mcp]>=1'` per [agent-frameworks](../SKILL.md#workflow) and keep `MCPAdapter` inside `async with` ([mcp](mcp/GUIDE.md) owns servers and clients, [mcp-setup](../../agent-harnesses/references/mcp-setup.md) owns host registration).
- Drive `GenericFakeChatModel` (`langchain_core.language_models.fake_chat_models`) with `InMemorySaver`, subclassing `bind_tools` to return `self` per fresh test instance.
- Add the `langsmith` warning filter from [langgraph](langgraph.md#gotchas) when running under `filterwarnings = ["error"]`.

## Gotchas

- **`create_react_agent` is pre-v1**: Migrate to `create_agent` and audit adjacent imports.
- **`langchain.mcp` beta warning and footprint**: It emits `LangChainBetaWarning` (scope with `"ignore::langchain_core._api.beta_decorator.LangChainBetaWarning"` under `filterwarnings = ["error"]`), pulls heavy third-party `fastmcp` (both `httpx` and `httpx2`), and replaces `langchain-mcp-adapters` ([migration guide](https://docs.langchain.com/oss/python/migrate/langchain-mcp-adapters), never mix both).
- **MCP elicitation bridge**: `langchain.mcp.elicitation` bridges server prompts into LangGraph `interrupt()`.
- **Streaming `tool_calls` deltas**: `message.tool_calls` streams incremental chunks rather than merged dicts, so accumulate chunks before validating or executing calls.
- **MCP string targets**: Require `http(s)` URLs since FastMCP resolves strings as local paths first, and never pass untrusted strings to launching transports.

## Official Skills

- [langchain-ai/langchain-skills](https://github.com/langchain-ai/langchain-skills) (`ecosystem-primer`, `langchain-fundamentals`, `langchain-middleware`, `langchain-rag`, `langchain-dependencies`), vetted per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Agents](https://docs.langchain.com/oss/python/langchain/agents)
- [Middleware](https://docs.langchain.com/oss/python/langchain/middleware/overview)
- [Structured output](https://docs.langchain.com/oss/python/langchain/structured-output)
- [MCP](https://docs.langchain.com/oss/python/langchain/mcp)
- [Unit testing](https://docs.langchain.com/oss/python/langchain/test/unit-testing)
- [Changelog](https://docs.langchain.com/oss/python/releases/changelog)
- [GitHub releases](https://github.com/langchain-ai/langchain/releases)
- [v1 migration](https://docs.langchain.com/oss/python/migrate/langchain-v1)
- [Live docs & MCP](https://docs.langchain.com/use-these-docs)
- [evaluation](evaluation/GUIDE.md)
- [pydantic](../../python/references/pydantic.md)
- [observability](../../python/references/observability.md)
