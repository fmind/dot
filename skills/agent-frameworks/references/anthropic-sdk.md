---
name: anthropic-sdk
description: "Async Claude calls via Vertex ADC or API key, caching, and parsed outputs."
---

# Anthropic Python SDK (`2.16+`, `2.18+` latest)

Use `anthropic` directly when integrating Claude models via Vertex AI (`anthropic[vertex]`, `AsyncAnthropicVertex`), Anthropic-managed Claude on Google Cloud (`anthropic[google_cloud]`, `AsyncAnthropicGoogleCloud`), or Anthropic API (`AsyncAnthropic`). Follow [request contracts](request-contracts.md) for cross-provider rules.

## Workflow

### 1. Choose auth and async client

- On GCP, use `AsyncAnthropicVertex(project_id=project, region="global")` for Google-managed Vertex AI or `AsyncAnthropicGoogleCloud(project=project, location="global", workspace_id=...)` for Anthropic-managed full API (GCP ADC plus Marketplace billing, first-party model IDs); handle `APIConnectionError` on GCP credential-refresh failures.
- For direct Anthropic API calls, inject `ANTHROPIC_API_KEY` via secret store or `with-secret` with `AsyncAnthropic(timeout=60.0, max_retries=2)` on built-in `httpx2`, noting `2.18.0` lowered the default silent SSE stream timeout from 10m to 5m (`APITimeoutError` on long high/max-effort thinking streams).

### 2. Parse typed outputs natively

- Pass `output_format=MyModel` on `await client.messages.parse(...)` and read `message.parsed_output` rather than parsing raw JSON strings manually.

### 3. Respect Claude 5.x constraints

- Follow [request contracts](request-contracts.md#cross-provider-contracts) (no sampling params or assistant prefills, `tool_choice={"type": "auto"}` plus `strict: true`, append-only turns) and pace bursts to avoid ramp-limit 429s.
- Steer adaptive thinking via `output_config={"effort": "low"|"medium"|"high"|"xhigh"|"max"}` (or `thinking={"type": "between_tools"}` on Sonnet 5.5), never legacy `thinking={"type": "enabled", "budget_tokens": ...}` or `"disabled"` (HTTP 400).

### 4. Enable prompt caching and OTel safely

- Mark static system prompts and tool definitions with `cache_control: {"type": "ephemeral"}` at prefix boundaries.
- Record `gen_ai.*` spans without logging secrets or unapproved bodies.

## Documentation

- [Anthropic Python SDK](https://github.com/anthropics/anthropic-sdk-python)
- [Claude on Vertex AI](https://platform.claude.com/docs/en/build-with-claude/claude-models-on-google-cloud/google-managed)
- [Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)
