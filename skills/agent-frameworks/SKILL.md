---
name: agent-frameworks
description: "AI agents & MCP servers: Gemini/Claude/OpenAI/OpenRouter, ADK, Genkit Go, LangGraph, RAG, prompts, A2A, ACP."
---

# Agent Frameworks & Model Providers

Default to GCP Agent Platform with ADC, explicit project, `global`, and the latest GA model with high thinking ([request-contracts](references/request-contracts.md)).

Never auto-fallback to ambient keys, and selecting a framework never authorizes provider calls, traces, or deploys.

## Workflow

### Choose a framework tier

- **Direct SDK (`google.golang.org/genai` or `google-genai`)**: Use for single calls, deterministic chains, or a bounded single-agent loop (~50 to 80 LOC with stdlib `net/http` in Go or `httpx2` in Python).
- **Genkit Go (`github.com/firebase/genkit/go`)**: Use for Go apps needing typed generative flows, schema-backed tools, `net/http` flow handlers, or Firebase integration without full multi-agent orchestration.
- **Google ADK (`google.golang.org/adk/v2` or `google-adk`)**: Use as the primary GCP framework for managed sessions, `Workflow` graphs, `adk eval`, A2A, or Agent Runtime (`agents-cli` is opt-in).
- **MCP SDK (`modelcontextprotocol/go-sdk` or `mcp`)**: Use Go for static CLI/server MCP bridges and endpoints, or Python `mcp>=2` in Python stacks.
- **LangGraph (`langgraph`, opt-in `langchain`)**: Use as the secondary Python tier for durable checkpoints, HITL interrupts, or cyclical non-Google graphs.
- **PydanticAI (`pydantic-ai-slim[<provider>]`)**: Use as a lean typed non-Google Python option without checkpoints, and skip fat `pydantic-ai`.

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
- [acp](references/acp.md): ACP editor-agent sessions, capability negotiation, streaming, and permission handling.
- [agents-cli](references/agents-cli/GUIDE.md): Scaffold, test, eval, and deploy enterprise ADK agents with agents-cli.
- [anthropic-sdk](references/anthropic-sdk.md): Async Claude calls via Vertex ADC or API key, caching, and parsed outputs.
- [evaluation](references/evaluation/GUIDE.md): Evaluate prompts, retrieval, and agents with graded multi-trial runs.
- [genkit-go](references/genkit-go.md): Build typed Go generative AI flows, tools, and HTTP endpoints with Firebase Genkit Go and Vertex AI.
- [google-adk](references/google-adk.md): Build Google ADK agents, workflows, tools, and sessions.
- [google-genai](references/google-genai.md): Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai.
- [langchain](references/langchain.md): Use LangChain create_agent, middleware, and MCP tools in LangGraph.
- [langgraph](references/langgraph.md): Build durable LangGraph workflows, checkpoints, streaming, and interrupts.
- [mcp](references/mcp/GUIDE.md): MCP tool and context clients/servers, transports, schemas, and protocol tests.
- [openai-and-openrouter](references/openai-and-openrouter.md): Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys.
- [rag-and-vectors](references/rag-and-vectors.md): Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings.
- [system-prompts](references/system-prompts.md): Design layered cache-friendly system prompts, guardrails, and schemas.

<!-- guides:end -->

## Documentation

- [go](../go/SKILL.md)
- [python](../python/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
- [finops](../finops/SKILL.md)
- [code-security](../code-security/SKILL.md)
- [dot-cli](../dot-cli/SKILL.md)
