---
name: openai-and-openrouter
description: "Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys."
---

# OpenAI SDK & OpenRouter

Use `openai` (`AsyncOpenAI`, keeping locks current for credential-header and streaming-error redaction plus session spend limits) for OpenAI integrations.

Point `AsyncOpenAI` at OpenRouter (`https://openrouter.ai/api/v1`) for opt-in multi-vendor routing.

Follow [OpenAI Responses API invariants](request-contracts.md#openai-responses-api) and keep `OPENAI_API_KEY` (or Workload Identity) strictly separate from `OPENROUTER_API_KEY`, never exporting either globally.

## OpenAI Responses API

### 1. Authenticate safely and use `client.responses`

- Prefer `AsyncOpenAI(..., workload_identity=...)` where federated OIDC applies, or inject a scoped `OPENAI_API_KEY` per process via `with-secret` or secret manager.
- Set explicit timeouts and retries using `http_client=httpx2.AsyncClient(...)` or SDK defaults.
- Call `await client.responses.parse(...)` rather than legacy `chat.completions` for structured outputs and reasoning models.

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

- Keep `store=False` unless server-side state is explicitly authorized, and mark tools `strict: true` with `additionalProperties: false` via Pydantic schemas.
- Bound `max_output_tokens` and `max_tool_calls`, and fail closed when `output_parsed is None`.

## OpenRouter (Opt-In Multi-Vendor Routing)

### 1. Scope `OPENROUTER_API_KEY` and query targeted metadata

- Load `OPENROUTER_API_KEY` per process from a secret manager into `Authorization: Bearer $OPENROUTER_API_KEY` (never global env, config literals, CLI args, logs, or examples).
- Query `GET /api/v1/model/<vendor>/<model>` (or `/models/<vendor>/<model>/endpoints`) for `supported_parameters` instead of the large `/api/v1/models` dump, passing direct slugs (`<vendor>/<model>`, not `openrouter/<vendor>/<model>`).

### 2. Probe read-only, configure client, and handle batches

- Verify auth privately via `GET /api/v1/key` (checks key validity, not paid model access).
- Pass explicit `base_url="https://openrouter.ai/api/v1"` and `api_key=openrouter_key` to `AsyncOpenAI`, preferring stateless `POST /api/v1/responses` with full conversation history.
- Bound `/chat/completions` with `max_tokens` plus timeout, and set `provider.require_parameters` when dropped parameters would break callers.
- Use `POST /api/v1/batches` for offline jobs (24h window, ~1m `GET /api/v1/batches/{id}` polling, `custom_id` matching, normal model slug, `/v1/responses` supported where advertised).
- Note that batches route to the cheapest batch provider, reserve estimated credits upfront, and reject unsupported models.

### 3. Classify failures without auto-switching

- Separate bad keys, empty credit, rate limits (`Retry-After`), and upstream errors without auto-switching models, accounts, or providers.
- Isolate customer keys per [customer isolation](../../dot-cli/references/isolation.md).

## Documentation

- [OpenAI Python SDK](https://github.com/openai/openai-python)
- [Responses API](https://developers.openai.com/api/reference/resources/responses)
- [Structured outputs](https://developers.openai.com/api/docs/guides/structured-outputs)
- [OpenRouter auth](https://openrouter.ai/docs/api_reference/authentication)
- [OpenRouter API reference](https://openrouter.ai/docs/api_reference/overview)
- [OpenRouter models](https://openrouter.ai/models)
- [OpenRouter provider routing](https://openrouter.ai/docs/guides/routing/provider-selection)
- [OpenRouter Batch API](https://openrouter.ai/docs/batch-quickstart)
