---
name: agent-frameworks
description: "AI agents & MCP servers: ADK, Antigravity SDK, LangGraph, MCP, A2A, RAG, Gemini/Claude/OpenAI/OpenRouter, prompts."
---

# Agent Frameworks & Model Providers

Default to GCP Agent Platform with ADC, explicit project, `global`, and the latest GA model with high thinking ([request-contracts](references/request-contracts.md)).

Never auto-fallback to ambient keys, and selecting a framework never authorizes provider calls, traces, or deploys.

## Workflow

### Choose a framework tier

- **Direct SDK (`google.golang.org/genai` or `google-genai`)**: Use for single calls, deterministic chains, or a bounded single-agent loop.
- **Google ADK (`google.golang.org/adk/v2` or `google-adk`)**: Use as the primary GCP framework for managed sessions, `Workflow` graphs, `adk eval`, A2A, or Agent Runtime (`agents-cli` is opt-in).
- **Antigravity SDK (`google-antigravity`)**: Use when an embedded local coding harness with explicit deny-all policies pays off over `google-adk`.
- **MCP SDK (`modelcontextprotocol/go-sdk` or `mcp`)**: Use Go for static CLI/server MCP bridges and endpoints, or Python `mcp>=2` in Python stacks.
- **A2A (`a2a-go` or `a2a-python`)**: Use for cross-service agent delegation via Agent Cards and task lifecycles.
- **LangGraph (`langgraph`, opt-in `langchain`)**: Use as the secondary Python tier for durable checkpoints, HITL interrupts, or cyclical non-Google graphs.
- **PydanticAI (`pydantic-ai-slim[<provider>]`)**: Use as a lean typed non-Google Python secondary option without checkpoints, and skip fat `pydantic-ai`.

### Install and scope keys

- Scope credentials via secret manager or `dot secret`, follow [request-contracts](references/request-contracts.md), and load `system-prompts`, `evaluation`, or `rag-and-vectors` as needed.

```bash
go get <module>@<version>
# Python repos:
uv add <pkg>
```

## Task guides

<!-- guides:start -->

- [a2a](references/a2a.md): A2A clients, servers, Agent Cards, task lifecycle, and official guidance.
- [anthropic-sdk](references/anthropic-sdk.md): Async Claude calls via Vertex ADC or API key, caching, and parsed outputs.
- [antigravity-sdk](references/antigravity-sdk.md): Guardrails for google-antigravity Python SDK auth, policies, local models, and official skills.
- [evaluation](references/evaluation/GUIDE.md): Evaluate prompts, retrieval, and agents with graded multi-trial runs.
- [google-adk](references/google-adk/GUIDE.md): Build Google ADK agents, workflows, tools, sessions, and opt-in agents-cli scaffolds.
- [google-genai](references/google-genai.md): Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai.
- [langgraph](references/langgraph.md): Guardrails for LangGraph and LangChain checkpoints, interrupts, middleware, and official skills.
- [mcp](references/mcp/GUIDE.md): MCP tool and context clients/servers, transports, schemas, and protocol tests.
- [openai-and-openrouter](references/openai-and-openrouter.md): Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys.
- [rag-and-vectors](references/rag-and-vectors.md): Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings.
- [system-prompts](references/system-prompts.md): Design layered cache-friendly system prompts, guardrails, and schemas.

<!-- guides:end -->

## Documentation

- [go](../go/SKILL.md)
- [python](../python/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
- [finops](../estimate/references/finops.md)
- [code-security](../code-security/SKILL.md)
- [dot-cli](../dot-cli/SKILL.md)
