---
name: agent-frameworks
description: "AI agents & MCP servers: ADK, Antigravity SDK, LangGraph, MCP, A2A, RAG, Gemini/Claude/OpenAI/OpenRouter, prompts."
---

# Agent Frameworks & Model Providers

Default to GCP Agent Platform with ADC, explicit project, `global`, and the latest GA model with `thinking_level="HIGH"`.

Verify live model IDs, context limits, and pricing from the target provider catalog, never memory, and route routine calls to bulk or efficiency tiers.

Never auto-fallback to ambient keys, and selecting a framework never authorizes provider calls, traces, or deploys.

## Workflow

### Choose a framework tier

- **Direct SDK (`google.golang.org/genai` or `google-genai`)**: Single calls, deterministic chains, or a bounded single-agent loop.
- **Google ADK (`google.golang.org/adk/v2` or `google-adk`)**: Primary GCP tier for sessions, `Workflow` graphs, `adk eval`, A2A, or Agent Runtime (`agents-cli` opt-in).
- **Antigravity SDK (`google-antigravity`)**: Embedded local coding harness with explicit deny-all policies when `google-adk` does not fit.
- **MCP SDK (`modelcontextprotocol/go-sdk` or `mcp`)**: Go for static CLI or server bridges, or Python `mcp` in Python stacks.
- **A2A (`a2a-go` or `a2a-python`)**: Cross-service agent delegation via Agent Cards and task lifecycles.
- **LangGraph (`langgraph`, opt-in `langchain`)**: Secondary Python tier for durable checkpoints, HITL interrupts, or cyclical non-Google graphs.
- **PydanticAI (`pydantic-ai-slim[<provider>]`)**: Lean typed non-Google Python option without checkpoints, skipping fat `pydantic-ai`.

### Prompts, schemas, and keys

- **Scope credentials**: Inject keys per process via secret manager or `dot secret`, never global env exports.
- **Layer prompts by stability**: Put static instructions and tool schemas first for prefix caching, skipping `CAPS`/`MUST` walls and over-triggering nudges.
- **Enforce trust boundaries in code**: Delimit untrusted inputs, gate authority and spend in runtime code, validate schemas, and fail closed on bad payloads.
- **Isolate prompt changes**: Measure one edit at a time via [evaluation](references/evaluation.md), and pair large corpora with [rag-and-vectors](references/rag-and-vectors.md).

## Task guides

<!-- guides:start -->

- [a2a](references/a2a.md): A2A clients, servers, Agent Cards, task lifecycle, and official guidance.
- [anthropic-sdk](references/anthropic-sdk.md): Async Claude calls via Vertex ADC or API key, caching, and parsed outputs.
- [antigravity-sdk](references/antigravity-sdk.md): Guardrails for google-antigravity Python SDK auth, policies, local models, and official skills.
- [evaluation](references/evaluation.md): Evaluate prompts, retrieval, and agents with graded multi-trial runs.
- [google-adk](references/google-adk/GUIDE.md): Build Google ADK agents, workflows, tools, sessions, and opt-in agents-cli scaffolds.
- [google-genai](references/google-genai.md): Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai.
- [langgraph](references/langgraph.md): Guardrails for LangGraph and LangChain checkpoints, interrupts, middleware, and official skills.
- [mcp](references/mcp/GUIDE.md): MCP tool and context clients/servers, transports, schemas, and protocol tests.
- [openai-and-openrouter](references/openai-and-openrouter.md): Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys.
- [rag-and-vectors](references/rag-and-vectors.md): Build pgvector/DuckDB hybrid RAG, tenant ACLs, and Gemini embeddings.

<!-- guides:end -->

## Documentation

- [go](../go/SKILL.md)
- [python](../python/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
- [finops](../estimate/references/finops.md)
- [code-security](../code-security/SKILL.md)
- [dot-cli](../dot-cli/SKILL.md)
