---
name: agent-frameworks
description: "AI agents & MCP servers: Gemini/Claude/OpenAI/OpenRouter, ADK, LangGraph, RAG, prompts, LangExtract, A2A, ACP."
---

# Agent Frameworks & Model Providers

Default to GCP Agent Platform with ADC, explicit project, `global`, and the latest GA model with high thinking ([request-contracts](references/request-contracts.md)).

Never auto-fallback to ambient keys, and remember that selecting a framework never authorizes provider calls, traces, or deploys.

## Workflow

### Choose a framework tier

- **Direct SDK (`google-genai`)**: Use for single calls, deterministic chains, or a bounded single-agent loop (~50 to 80 LOC with `google-genai` 3.x and pure `httpx2`).
- **Google ADK (`google-adk>=2.17.1`)**: Use as the primary GCP framework for managed sessions, `Workflow` graphs, `adk eval`, A2A, or Agent Runtime (`agents-cli` strictly opt-in for enterprise scaffolds).
- **LangGraph (`langgraph`, opt-in `langchain`)**: Use as the secondary tier for durable checkpoints, HITL interrupts, or cyclical non-Google graphs.
- **PydanticAI (`pydantic-ai-slim[<provider>]`)**: Use as a lean typed non-Google option without checkpoints, and skip fat `pydantic-ai`.

### Install and scope keys

- Scope credentials via secret manager or `with-secret`, follow [request-contracts](references/request-contracts.md), and load `system-prompts`, `evaluation`, or `rag-and-vectors` as needed.

```bash
UV_MALWARE_CHECK=1 uv add --preview-features malware-check <pkg>
```

## Task guides

<!-- guides:start -->

- [a2a](references/a2a.md): A2A clients, servers, Agent Cards, task lifecycle, and official guidance.
- [acp](references/acp.md): ACP editor-agent sessions, capability negotiation, streaming, and permission handling.
- [agents-cli](references/agents-cli/GUIDE.md): Scaffold, test, eval, and deploy enterprise ADK agents with agents-cli.
- [anthropic-sdk](references/anthropic-sdk.md): Async Claude calls via Vertex ADC or API key, caching, and parsed outputs.
- [evaluation](references/evaluation/GUIDE.md): Evaluate prompts, retrieval, and agents with graded multi-trial runs.
- [google-adk](references/google-adk.md): Build Google ADK agents, workflows, tools, and sessions.
- [google-genai](references/google-genai.md): Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai.
- [langchain](references/langchain.md): Use LangChain create_agent, middleware, and MCP tools in LangGraph.
- [langextract](references/langextract.md): Source-grounded extraction with LangExtract and strict validation.
- [langgraph](references/langgraph.md): Build durable LangGraph workflows, checkpoints, streaming, and interrupts.
- [mcp](references/mcp/GUIDE.md): MCP tool and context clients/servers, transports, schemas, and protocol tests.
- [openai-and-openrouter](references/openai-and-openrouter.md): Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys.
- [rag-and-vectors](references/rag-and-vectors.md): Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings.
- [system-prompts](references/system-prompts.md): Design layered cache-friendly system prompts, guardrails, and schemas.

<!-- guides:end -->

## Documentation

- Companion skills: [python](../python/SKILL.md), [gcloud](../gcloud/SKILL.md), [finops](../finops/SKILL.md), [code-security](../code-security/SKILL.md), [dot-cli](../dot-cli/SKILL.md).
