---
name: google-genai
description: "Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai."
---

# Google Gen AI (`google-genai`)

Default to GCP Agent Platform with ADC, explicit project, and `global` (`aiplatform`/`vertex` hosts and IAM).

Use Gemini Developer API only on explicit request, as no personal Google key is stored here.

See [request contracts](request-contracts.md#gemini) for tiers, limits, `continuation_token`, implicit caching, and document inputs.

## GCP Agent Platform (Default)

### 1. Pin project, location, and thinking

- Ask if project is unset, use `global`, and pick a GA model per [model tiers](request-contracts.md#model-tiers).
- Set `ThinkingConfig(thinking_level="HIGH")`, never a model-ID suffix.

### 2. Authenticate via ADC

- Run `dot login gcp` to preserve ADC scopes (never `agents-cli login` per [google-adk](google-adk/GUIDE.md#agents-cli-opt-in)).
- Use attached SAs or impersonation in deploys and [gcloud](../../gcloud/SKILL.md) for IAM and APIs.
- Only when ADC is impossible and requested, inject an `aiplatform.googleapis.com`-restricted key via `dot secret` or `x-goog-api-key`.

### 3. Build an explicit client

- Pass `genai.Client(enterprise=True, project=project, location="global")` or `GOOGLE_GENAI_USE_ENTERPRISE=true` (never bare `Client()`).
- `google-genai` defaults to `v1beta1`, uses `httpx2` for `HttpOptions`, supports Interactions tool retrieval, and retries HTTP `529`.
- `global` has no residency guarantee, so refresh ADC in memory and classify auth, IAM, API, and quota errors separately.

## Async Patterns

### Structured output and loops

- Run `client.aio` inside an `asyncio` lifespan without wrapper frameworks.
- Use `AutomaticFunctionCallingConfig(disable=True)`, `max_turns`, spend caps, timeouts, and Pydantic validation on tool loops.
- Append `response.candidates[0].content` verbatim on tool turns to keep thought signatures.
- Reject empty `response.text` before calling `MyModel.model_validate_json(response.text)`.

### Long decodes, retries, and telemetry

- **Interactions**: Use `client.aio.interactions.create(..., previous_interaction_id=...)` or `background=True`, setting `store=False` when state must stay off.
- **Retries and batch**: Wrap 429, 503, and network errors per [api-client](../../python/references/api-client.md), using `client.aio.batches.create(...)` for bulk jobs.
- **Caching and OTel**: Follow [Gemini caching](request-contracts.md#gemini) and emit `gen_ai.*` spans without bodies per [observability](../../python/references/observability.md).

## Gemini Developer API (Opt-In)

Separate endpoint and quotas (`https://generativelanguage.googleapis.com` with `x-goog-api-key` header, never query strings or logs).

- **Scope key**: Inject per process via secret store (never global `GEMINI_API_KEY` or `GOOGLE_API_KEY`), passing `enterprise=False` and explicit `api_key`.
- **Pin `v1` IDs**: Developer API defaults to `v1` without `-latest` aliases, so pin exact IDs or set `HttpOptions(api_version="v1beta")`.
- **Disable logging**: Paid projects log payloads by default, so pass `GenerateContentConfig(store=False)` or turn off logging in Logs and Datasets.

## Go SDK (`google.golang.org/genai`)

- Initialize with `genai.NewClient(ctx, &genai.ClientConfig{Backend: genai.BackendVertexAI, Project: project, Location: "global"})` using ADC (or `genai.BackendEnterprise` if exposed by the locked SDK).
- Use `BackendGeminiAPI` with `APIKey` only on explicit Developer API requests.
- Pass bounded `context.WithTimeout`, `ThinkingConfig`, and `ResponseJsonSchema`, decoding via `encoding/json/v2` with [go/api-client](../../go/references/api-client.md).

## Documentation

- [Go Gen AI SDK](https://pkg.go.dev/google.golang.org/genai)
- [Agent Platform models](https://docs.cloud.google.com/gemini/platform/models)
- [Locations](https://docs.cloud.google.com/gemini/platform/resources/locations)
- [Gen AI Python SDK](https://googleapis.github.io/python-genai/)
- [AI Studio keys](https://aistudio.google.com/docs/api-key)
