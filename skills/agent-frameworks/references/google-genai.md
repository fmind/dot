---
name: google-genai
description: "Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai."
---

# Google Gen AI (`google-genai`)

Default to GCP Agent Platform with ADC, explicit project, and `global` (`aiplatform`/`vertex` hosts and IAM).

Use Gemini Developer API only on explicit request, as no personal Google key is stored here.

Docs: [Python SDK](https://googleapis.github.io/python-genai/), [Go SDK](https://pkg.go.dev/google.golang.org/genai), [Agent Platform models](https://docs.cloud.google.com/gemini/platform/models), [locations](https://docs.cloud.google.com/gemini/platform/resources/locations).

## GCP Agent Platform (Default)

### 1. Authenticate and build an explicit client

- Run `dot login gcp` to preserve ADC scopes (never `agents-cli login` per [google-adk](google-adk/GUIDE.md#agents-cli-opt-in)).
- Use attached SAs or impersonation in deploys and [gcloud](../../gcloud/SKILL.md) for IAM and APIs.
- Only when ADC is impossible and requested, inject an `aiplatform.googleapis.com`-restricted key via `dot secret` or `x-goog-api-key`.
- Pass `genai.Client(enterprise=True, project=project, location="global")` or `GOOGLE_GENAI_USE_ENTERPRISE=true` (never bare `Client()`).
- `google-genai` defaults to `v1beta1`, uses `httpx2` for `HttpOptions`, supports Interactions tool retrieval, and retries HTTP `529`.
- `global` has no residency guarantee, so refresh ADC in memory and classify auth, IAM, API, and quota errors separately.

### 2. Follow Gemini request invariants

- **Thinking levels**: Pass `ThinkingConfig(thinking_level="HIGH")` (never a model-ID suffix), since `thinking_budget` and `MINIMAL` on higher tiers return HTTP 400.
- **Sampling params**: Custom `temperature`, `top_p`, and `top_k` values are ignored on reasoning-tuned Gemini models.
- **Long decodes and limits**: Confirm live input/output limits and use `v1beta1` `continuation_token` or Interactions `background=True` beyond one foreground segment.
- **Implicit caching**: Durable prefix caching applies automatically, so set `cache_control={"mode": "off"}` on single-turn calls when write fees apply.
- **Native documents**: Modern Gemini models accept Office (`.docx`, `.doc`, `.pptx`, `.ppt`, `.xlsx`, `.xls`) and OpenDocument (`.odt`, `.odp`, `.ods`) files natively.

### 3. Structured loops, retries, and telemetry

- Run `client.aio` inside an `asyncio` lifespan with `AutomaticFunctionCallingConfig(disable=True)`, `max_turns`, spend caps, timeouts, and Pydantic validation.
- Append `response.candidates[0].content` verbatim on tool turns to preserve thought signatures.
- Reject empty `response.text` before calling `MyModel.model_validate_json(response.text)`.
- Use `client.aio.interactions.create(..., previous_interaction_id=...)` with `store=False` when state must stay off.
- Wrap 429, 503, and network errors per [api-client](../../python/references/api-client.md), using `client.aio.batches.create(...)` for bulk jobs and emitting `gen_ai.*` spans without bodies.

## Gemini Developer API (Opt-In)

Separate endpoint and quotas (`https://generativelanguage.googleapis.com` with `x-goog-api-key` header, never query strings or logs).

- **Scope key**: Inject per process via secret store (never global `GEMINI_API_KEY` or `GOOGLE_API_KEY`), passing `enterprise=False` and explicit `api_key`.
- **Pin `v1` IDs**: Developer API defaults to `v1` without `-latest` aliases, so pin exact IDs or set `HttpOptions(api_version="v1beta")`.
- **Disable logging**: Paid projects log payloads by default, so pass `GenerateContentConfig(store=False)` or disable logging in [AI Studio](https://aistudio.google.com/docs/api-key) Logs and Datasets.

## Go SDK (`google.golang.org/genai`)

- Initialize `genai.NewClient` with `Backend: genai.BackendVertexAI`, explicit `Project`, `Location: "global"`, and ADC (or `BackendEnterprise` if exposed).
- Use `BackendGeminiAPI` with `APIKey` only on explicit Developer API requests.
- Pass bounded `context.WithTimeout`, `ThinkingConfig`, and `ResponseJsonSchema`, decoding via `encoding/json/v2` with [go/http-api](../../go/references/http-api/GUIDE.md#hardened-outbound-clients).
