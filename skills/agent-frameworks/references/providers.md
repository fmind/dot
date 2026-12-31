---
name: providers
description: "Call Claude (Vertex/API), OpenAI Responses API, or OpenRouter in Go (primary) and Python."
---

# Non-Google Model Providers (Claude, OpenAI, OpenRouter)

Use when a project or customer mandates non-Google models instead of [google-genai](google-genai.md).

Verify live model IDs, capabilities, and pricing from provider catalogs first.

## Anthropic Claude (Vertex ADC or API)

- **Auth**: Prefer Vertex AI with ADC on GCP (`github.com/anthropics/anthropic-sdk-go/v2/vertex` or Python `AsyncAnthropicVertex`) over raw API keys.
- **Direct API keys**: On direct API, inject `ANTHROPIC_API_KEY` per process.
- **Requests**: Set explicit timeouts, bounded retries (`<= 2`), and prompt caching (`cache_control` on stable system/tool prefixes).
- **Reasoning and outputs**: Use adaptive thinking per live model docs and validate structured outputs against typed schemas.
- **Go SDK**: `github.com/anthropics/anthropic-sdk-go/v2` (confirm latest `/vN` via upstream README or `go doc`) with `encoding/json/v2` schema decoding and explicit `context.WithTimeout`.
- **Python SDK**: `anthropic` (`AsyncAnthropic` / `AsyncAnthropicVertex`) inside lifespan with `messages.parse` for Pydantic outputs.

## OpenAI Responses API

- **API choice**: Target the **Responses API** (`/v1/responses`) rather than legacy Chat Completions, setting explicit `reasoning` effort and strict structured outputs.
- **Auth**: Inject `OPENAI_API_KEY` per process or use workload identity where supported.
- **Safety and retries**: Disable data storage (`store: false`) on sensitive workloads and bound retries on `429`/`5xx`.
- **Go SDK**: `github.com/openai/openai-go/v4` (confirm latest `/vN` via upstream README or `go doc`) with explicit transport timeouts.
- **Python SDK**: `openai` (`AsyncOpenAI`) with `responses.parse` and Pydantic schemas.

## OpenRouter (multi-vendor routing)

- **When to use**: Multi-vendor comparisons or fallback routing with one OpenAI-compatible interface (`https://openrouter.ai/api/v1`).
- **Spend and usage**: Scope keys with spend limits per project and inspect actual token usage returned in responses.
- **Strict parameters**: Set `provider.require_parameters: true` (nested under the `provider` object, via `extra_body` in OpenAI SDK clients) when relying on structured outputs or tool calling.
- **Data retention**: Check zero-data-retention (ZDR) routing for sensitive inputs.
