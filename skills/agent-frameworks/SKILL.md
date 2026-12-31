---
name: agent-frameworks
description: "Go-first AI agents & MCP servers: Gemini (genai), Google ADK, MCP, RAG, evals, Claude/OpenAI/OpenRouter, Python client fallback."
---

# Agent Frameworks & Model Providers

Default to **Go** and **GCP Agent Platform** with ADC, explicit project, `global`, and the latest GA Gemini model with high reasoning effort.

Verify live model IDs, context limits, and pricing from the target provider catalog (never memory), routing routine calls to efficiency tiers.

Never auto-fallback to ambient keys, and selecting a framework never authorizes provider calls, traces, or deploys.

## Workflow

### Choose a framework tier (Go primary, Python when client requires)

- **Direct SDK (`google.golang.org/genai` or Python `google-genai`)**: Default for single calls, deterministic chains, or a bounded single-agent loop ([google-genai](references/google-genai.md)).
- **Google ADK (`google.golang.org/adk/v2` or Python `google-adk`)**: Primary GCP tier for sessions, workflows, `adk eval`, or A2A delegation ([google-adk](references/google-adk.md)).
- **MCP SDK (`modelcontextprotocol/go-sdk` or Python `mcp`)**: Go default for static CLI or HTTP tool servers, Python `mcp` in Python stacks ([mcp](references/mcp.md)).
- **Multi-surface tool adapter (`github.com/fmind/uai`)**: Wrap APIs, SDKs, or local tools once into Go SDK, CLI, MCP, HTTP, and Skill surfaces ([uai](../uai/SKILL.md)).
- **Other providers (Claude / OpenAI / OpenRouter)**: Use [providers](references/providers.md) when a project requires non-Google models.
- **Client Python fallbacks**: Keep client-mandated non-Google `langgraph` (durable checkpoints/HITL) or `pydantic-ai-slim[<provider>]` graphs isolated.
- Vet upstream skills via [vendor-skills](../agent-harnesses/references/vendor-skills.md).

### Prompts, schemas, and trust boundaries

- **Scope credentials**: Inject keys per process via [fnox](../mise/references/fnox.md) or a cloud secret manager, never global env exports.
- **Layer prompts by stability**: Put static instructions and tool schemas first for prefix caching, skipping `CAPS`/`MUST` walls.
- **Enforce trust boundaries in code**: Delimit untrusted inputs, gate authority and spend in runtime code, validate schemas, and fail closed on bad payloads.
- **Isolate changes**: Measure one edit at a time via [evaluation](references/evaluation.md), and pair large corpora with [rag-and-vectors](references/rag-and-vectors.md).

## Task guides

<!-- guides:start -->

- [evaluation](references/evaluation.md): Evaluate prompts, retrieval, and agents with graded multi-trial runs.
- [google-adk](references/google-adk.md): Build Go-first Google ADK agents, workflows, tools, sessions, and A2A links.
- [google-genai](references/google-genai.md): Call Gemini on GCP Agent Platform (ADC) or Developer API in Go (primary) and Python.
- [mcp](references/mcp.md): Build Go-first MCP clients and servers (stdio and hosted Streamable HTTP) with protocol tests.
- [providers](references/providers.md): Call Claude (Vertex/API), OpenAI Responses API, or OpenRouter in Go (primary) and Python.
- [rag-and-vectors](references/rag-and-vectors.md): Choose GCP Agent Search/Retrieval or pgvector/DuckDB hybrid RAG with tenant ACLs and Gemini embeddings.

<!-- guides:end -->

## Documentation

- [uai](../uai/SKILL.md)
- [go](../go/SKILL.md)
- [python](../python/SKILL.md)
- [gcloud](../gcloud/SKILL.md)
- [estimate/finops](../estimate/references/finops.md)
- [code-security](../code-security/SKILL.md)
