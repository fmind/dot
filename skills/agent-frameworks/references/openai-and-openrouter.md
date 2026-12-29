---
name: openai-and-openrouter
description: "Call OpenAI Responses API or route multi-vendor models via OpenRouter with scoped keys."
---

# OpenAI SDK & OpenRouter

Use `openai` (`AsyncOpenAI`) for OpenAI integrations, keeping locks current for credential-header and streaming-error redaction plus session spend limits.

Point `AsyncOpenAI` at OpenRouter (`https://openrouter.ai/api/v1`) for opt-in multi-vendor routing.

Keep `OPENAI_API_KEY` (or Workload Identity) strictly separate from `OPENROUTER_API_KEY`, never exporting either globally.

Docs: [OpenAI SDK](https://github.com/openai/openai-python), [Responses API](https://developers.openai.com/api/reference/resources/responses), [OpenRouter auth](https://openrouter.ai/docs/api_reference/authentication), [batches](https://openrouter.ai/docs/batch-quickstart).

## OpenAI Responses API

### 1. Authenticate and call `client.responses.parse`

- Prefer `AsyncOpenAI(..., workload_identity=...)` where federated OIDC applies, or inject a scoped `OPENAI_API_KEY` per process via `dot secret` or secret manager.
- Set explicit timeouts and retries using `http_client=httpx2.AsyncClient(...)` or SDK defaults.
- Skip legacy `chat.completions` for new reasoning or structured workloads in favor of `await client.responses.parse(...)`.

### 2. Enforce zero-retention and strict tools

- Pass `text_format=MyModel`, `reasoning={"effort": "high"}`, and `store=False` by default unless server-side state is explicitly authorized.
- Mark tools `strict: true` with `additionalProperties: false` via Pydantic, bound `max_output_tokens` and `max_tool_calls`, and fail closed if `output_parsed is None`.

## OpenRouter (Opt-In Multi-Vendor Routing)

### 1. Scope `OPENROUTER_API_KEY` and query targeted metadata

- Load `OPENROUTER_API_KEY` per process into `Authorization: Bearer $OPENROUTER_API_KEY` (never global env, config literals, CLI args, logs, or examples).
- Query `GET /api/v1/model/<vendor>/<model>` (or `/models/<vendor>/<model>/endpoints`) for `supported_parameters` instead of the large `/api/v1/models` dump.
- Pass direct slugs (`<vendor>/<model>`, not `openrouter/<vendor>/<model>`).

### 2. Probe read-only, configure client, and handle batches

- Verify auth privately via `GET /api/v1/key` (checks key validity, not paid model access).
- Pass `base_url="https://openrouter.ai/api/v1"` and `api_key=openrouter_key` to `AsyncOpenAI`, preferring stateless `POST /api/v1/responses` with full history.
- Bound `/chat/completions` with `max_tokens` plus timeout, and set `provider.require_parameters` when dropped parameters would break callers.
- Use `POST /api/v1/batches` for offline jobs (24h window, ~1m `GET /api/v1/batches/{id}` polling, `custom_id` matching, normal slug, `/v1/responses` where advertised).
- Batches route to the cheapest batch provider, reserve estimated credits upfront, and reject unsupported models.

### 3. Classify failures without auto-switching

- Separate bad keys, empty credit, rate limits (`Retry-After`), and upstream errors without auto-switching models, accounts, or providers.
- Isolate customer keys per [customer isolation](../../dot-cli/references/isolation.md).

## Go SDK (`github.com/openai/openai-go`)

- Use `openai-go` with `option.WithBaseURL("https://openrouter.ai/api/v1")` for opt-in OpenRouter routing and `dot secret`-injected per-process keys.
- Prefer stateless Responses API calls with `context.WithTimeout`, `store: false`, and strict JSON schemas.
