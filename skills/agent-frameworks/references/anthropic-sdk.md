---
name: anthropic-sdk
description: "Async Claude calls via Vertex ADC or API key, caching, and parsed outputs."
---

# Anthropic Python SDK

Use `anthropic` directly for Claude via Vertex AI (`anthropic[vertex]`), Anthropic-managed Claude on Google Cloud (`anthropic[google_cloud]`), or the Anthropic API.

Follow [request contracts](request-contracts.md) for cross-provider rules.

## Workflow

### 1. Choose auth and async client

- On GCP, use `AsyncAnthropicVertex(project_id=project, region="global")` for Google-managed Vertex AI.
- For Anthropic-managed Marketplace billing with first-party model IDs, use `AsyncAnthropicGoogleCloud(project=project, location="global", workspace_id=...)`.
- Handle `APIConnectionError` on GCP credential-refresh failures.
- For direct Anthropic API calls, inject `ANTHROPIC_API_KEY` via secret store or `dot secret` with `AsyncAnthropic(timeout=60.0, max_retries=2)` on built-in `httpx2`.
- Note the default silent SSE stream timeout is 5m, which can raise `APITimeoutError` on long high/max-effort thinking streams.

### 2. Parse typed outputs natively

- Pass `output_format=MyModel` on `await client.messages.parse(...)` and read `message.parsed_output` rather than parsing raw JSON strings manually.

### 3. Follow Claude invariants

- Follow [Claude request contracts](request-contracts.md#claude) and pace bursts to avoid ramp-limit 429s.
- Keep `output_config={"effort": ...}` (or `thinking={"type": "between_tools"}` where supported) instead of legacy thinking flags.

### 4. Enable prompt caching and OTel safely

- Mark static system prompts and tool definitions with `cache_control: {"type": "ephemeral"}` at prefix boundaries.
- Record `gen_ai.*` spans without logging secrets or unapproved bodies.

## Go SDK (`github.com/anthropics/anthropic-sdk-go`)

- Use `anthropic-sdk-go` with Vertex ADC (`option.WithVertex` / platform config) or `dot secret`-injected `ANTHROPIC_API_KEY`.
- Pass bounded `context.WithTimeout`, structured JSON schemas, and prompt-cache breakpoints matching the Python rules above.

## Documentation

- [Anthropic Python SDK](https://github.com/anthropics/anthropic-sdk-python)
- [Claude on Vertex AI](https://platform.claude.com/docs/en/build-with-claude/claude-models-on-google-cloud/google-managed)
- [Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)
