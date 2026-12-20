---
name: openai-and-openrouter
description: "Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys."
---

# OpenAI SDK & OpenRouter

Use `openai` (`AsyncOpenAI`, `3.59+` credential-header redaction and session spend limits, `3.60+` compaction, `3.61+` Evals/saved-prompt deprecations, `3.64+` streaming error redaction) for OpenAI integrations, or point `AsyncOpenAI` at OpenRouter (`https://openrouter.ai/api/v1`) for multi-vendor routing. Follow [request contracts](request-contracts.md) and keep credentials strictly distinct: `OPENAI_API_KEY` (or Workload Identity) for OpenAI and `OPENROUTER_API_KEY` for OpenRouter, never overloading `OPENAI_API_KEY` or exporting either globally.

## OpenAI Responses API

### 1. Authenticate safely and default to `client.responses`

- Prefer `AsyncOpenAI(..., workload_identity=...)` where federated OIDC applies, or inject a scoped `OPENAI_API_KEY` per process via `with-secret` or secret manager, with explicit timeouts and retries (`http_client=httpx2.AsyncClient(...)` or SDK defaults).
- Prefer `await client.responses.parse(...)` over legacy `chat.completions` for structured outputs and reasoning models.

```python
response = await client.responses.parse(
    model="<verified-model-id>",
    instructions=SYSTEM_PROMPT,
    input=user_input,
    text_format=MyModel,
    reasoning={"effort": "high"},
    store=False,
)
parsed = response.output_parsed
```

### 2. Enforce zero-retention and strict tools

- Default `store=False` unless server-side response state is explicitly authorized, and mark function tools `strict: true` (`additionalProperties: false` via Pydantic schemas).
- Bound `max_output_tokens` and `max_tool_calls`, and fail closed when `output_parsed is None` (refusal or truncation).

## OpenRouter (Opt-In Multi-Vendor Routing)

### 1. Scope `OPENROUTER_API_KEY` and query targeted metadata

- Load `OPENROUTER_API_KEY` per process from a secret manager into `Authorization: Bearer $OPENROUTER_API_KEY` (never global env, config literals, CLI args, logs, or examples).
- Inspect `GET /api/v1/model/<vendor>/<model>` (or `/models/<vendor>/<model>/endpoints`) for `supported_parameters` instead of the ~800 KB `/api/v1/models` dump, passing direct slugs (`google/gemini-4-hydrogen`, not `openrouter/google/gemini-4-hydrogen`).

### 2. Probe read-only, configure client, and handle batches

- Verify auth privately via `GET /api/v1/key` (checks key, not paid model access).
- Pass explicit `base_url="https://openrouter.ai/api/v1"` and `api_key=openrouter_key` to `AsyncOpenAI`, prefer stateless `POST /api/v1/responses` (sending full conversation history) when supported, bound `/chat/completions` with `max_tokens` plus timeout, and set `provider.require_parameters` when dropped parameters would break callers.
- For offline workloads, use `POST /api/v1/batches` (including `/v1/responses` batches where supported; [Batch API](https://openrouter.ai/docs/batch-quickstart): normal model slug, 24h window, ~1m `GET /api/v1/batches/{id}` polling, `custom_id` matching), which routes to the cheapest batch provider, reserves estimated credits upfront, and rejects unsupported models.

### 3. Classify failures without auto-switching

- Separate bad keys, empty credit, rate limits (`Retry-After`), and upstream errors without auto-switching models, accounts, or providers.
- Isolate customer keys per [customer isolation](../../dot-cli/references/authentication.md#customer-overrides-and-isolation).

## Documentation

- [OpenAI Python SDK](https://github.com/openai/openai-python)
- [Responses API](https://developers.openai.com/api/reference/resources/responses)
- [Structured outputs](https://developers.openai.com/api/docs/guides/structured-outputs)
- [OpenRouter auth](https://openrouter.ai/docs/api_reference/authentication)
- [OpenRouter API reference](https://openrouter.ai/docs/api_reference/overview)
- [OpenRouter models](https://openrouter.ai/models)
- [OpenRouter provider routing](https://openrouter.ai/docs/guides/routing/provider-selection)
