---
name: anthropic-sdk
description: "Async Claude calls via Vertex ADC or API key, caching, and parsed outputs."
---

# Anthropic Python SDK

Use `anthropic` directly for Claude via Vertex AI (`anthropic[vertex]`), Marketplace (`anthropic[google_cloud]`), or the Anthropic API.

Docs: [SDK](https://github.com/anthropics/anthropic-sdk-python), [Vertex Claude](https://platform.claude.com/docs/en/build-with-claude/claude-models-on-google-cloud/google-managed), [caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching).

## Workflow

### 1. Choose auth and async client

- On GCP, use `AsyncAnthropicVertex(project_id=project, region="global")` for Google-managed Vertex AI.
- For Anthropic-managed Marketplace billing with first-party model IDs, use `AsyncAnthropicGoogleCloud(project=project, location="global", workspace_id=...)`.
- Handle `APIConnectionError` on GCP credential-refresh failures.
- For direct API calls, inject `ANTHROPIC_API_KEY` via secret store or `dot secret` with `AsyncAnthropic(timeout=60.0, max_retries=2)` on built-in `httpx2`.
- Default silent SSE stream timeout is 5m, which can raise `APITimeoutError` on long high or max-effort thinking streams.

### 2. Parse typed outputs natively

- Pass `output_format=MyModel` on `await client.messages.parse(...)` and read `message.parsed_output` instead of parsing raw JSON strings manually.

### 3. Follow Claude request invariants

- **Sampling and prefills**: Omit custom sampling params and trailing assistant prefills on current reasoning models because they return HTTP 400.
- **Tool choice**: Keep `tool_choice: {"type": "auto"}` with `strict: true`, since `any` or named tools return HTTP 400.
- **Adaptive thinking**: Control depth via `output_config={"effort": "low"|"medium"|"high"|"xhigh"|"max"}`, or `thinking={"type": "between_tools"}` where supported.
- **Legacy thinking flags**: Never send `thinking={"type": "enabled", "budget_tokens": ...}` or `"disabled"`, which return HTTP 400.
- **Pacing**: Pace request bursts to avoid ramp-limit 429s.

### 4. Cache prefixes and keep turns append-only

- Mark static system prompts and tool definitions with `cache_control: {"type": "ephemeral"}` at byte-stable prefix boundaries.
- Keep conversation turns append-only, since mutating prior turns invalidates thinking blocks with HTTP 400.
- Record `gen_ai.*` spans without logging secrets or unapproved bodies.

## Go SDK (`github.com/anthropics/anthropic-sdk-go`)

- Use `anthropic-sdk-go` with Vertex ADC (`option.WithVertex` or platform config) or `dot secret`-injected `ANTHROPIC_API_KEY`.
- Pass bounded `context.WithTimeout`, structured JSON schemas, and prompt-cache breakpoints matching the Python rules above.
