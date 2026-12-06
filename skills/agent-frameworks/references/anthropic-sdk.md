---
name: anthropic-sdk
description: "Async Claude calls via Vertex ADC or API key, caching, and parsed outputs."
---

# Anthropic Python SDK (`2.14+`)

Use `anthropic` directly when integrating Claude models via Vertex AI (`anthropic[vertex]`, `AsyncAnthropicVertex`), Anthropic-managed Claude on Google Cloud (`anthropic[google_cloud]`, `AsyncAnthropicGoogleCloud`), or Anthropic API (`AsyncAnthropic`). Follow [request contracts](request-contracts.md) for cross-provider rules.

## Workflow

1. **Choose auth & async client**: on GCP, pick `AsyncAnthropicVertex(project_id=project, region="global")` (Google-managed Vertex AI) or `AsyncAnthropicGoogleCloud(project=project, location="global", workspace_id=...)` (stabilized in `2.14.0`: Anthropic-managed full API, GCP ADC + Marketplace billing, first-party model IDs). For direct Anthropic API calls, inject `ANTHROPIC_API_KEY` via `with-secret` / secret store using `AsyncAnthropic(timeout=60.0, max_retries=2)` on built-in `httpx2` (`2.14+` fixes `proxy=` / `trust_env=False`).
1. **Parse typed outputs natively**: pass `output_format=MyModel` on `await client.messages.parse(...)` and read `message.parsed_output` rather than parsing raw JSON strings manually.
1. **Respect Claude 5.x constraints**: omit sampling params (`temperature`, `top_p`, `top_k`) and trailing assistant prefills. Keep `tool_choice={"type": "auto"}` with `strict: true` schemas on Opus 5.5, Sonnet 5.5, Haiku 5.5, and Fable 5.2 (HTTP 400 on `any` or named tool forcing). Enable `thinking=...` cleanly, keep conversation turns append-only (mutating prior turns invalidates thinking blocks and cache prefixes), and pace sudden bursts (automated ramp limits can trigger 429 below ITPM/OTPM ceilings).
1. **Enable prompt caching & OTel safely**: mark static system prompts and tool definitions with `cache_control: {"type": "ephemeral"}` at prefix boundaries, and record `gen_ai.*` latency/usage spans without logging secret tokens or unapproved bodies.

## Documentation

- [Anthropic Python SDK](https://github.com/anthropics/anthropic-sdk-python) · [Claude on Vertex AI](https://platform.claude.com/docs/en/build-with-claude/claude-models-on-google-cloud/google-managed) · [Prompt caching](https://platform.claude.com/docs/en/build-with-claude/prompt-caching)
