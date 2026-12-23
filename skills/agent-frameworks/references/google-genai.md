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

- Run `dot login gcp` to keep scopes dropped by bare `gcloud auth application-default login` (`agents-cli login` overwrites scopes per [agents-cli](agents-cli/GUIDE.md#gotchas)).
- Use attached SAs or impersonation in deploys and [gcloud](../../gcloud/SKILL.md) for IAM and APIs.
- Only when ADC is impossible and requested, inject an `aiplatform.googleapis.com`-restricted key via secret manager, `with-secret`, or `x-goog-api-key` (never `GOOGLE_API_KEY`, `GEMINI_API_KEY`, URLs, or mixed with ADC).

### 3. Build an explicit client

- Pass `genai.Client(enterprise=True, project=project, location="global")` or `GOOGLE_GENAI_USE_ENTERPRISE=true` (`vertexai=True` on older SDKs), never bare `Client()` with exported keys.
- Modern `google-genai` keeps `v1beta1`, uses `httpx2` for `HttpOptions`, supports Interactions tool retrieval, and retries HTTP `529`.
- `global` routes via `https://aiplatform.googleapis.com` without residency guarantees, so refresh ADC in memory and classify auth, API, IAM, access, and quota errors separately.

## Async Patterns

### Structured output and loops

- Run `client.aio` inside an `asyncio` lifespan without wrapper frameworks.
- For thin tool loops, use `AutomaticFunctionCallingConfig(disable=True)`, `max_turns`, token/spend caps, timeout, code-enforced auth, and Pydantic validation.
- Append `response.candidates[0].content` verbatim on tool turns to keep thought signatures.

### Long decodes, retries, and telemetry

- **Interactions**: Use `client.aio.interactions.create(..., previous_interaction_id=...)` or `background=True`, setting `store=False` when server state must be off.
- **Retries and batch**: Wrap 429, 503, and network errors per [api-client](../../python/references/api-client.md), and use `client.aio.batches.create(...)` for bulk jobs.
- **Caching and OTel**: Follow [Gemini caching](request-contracts.md#gemini) (`cache_control={"mode": "off"}`), and emit `gen_ai.*` spans without bodies ([observability](../../python/references/observability.md)).

```python
response = await client.aio.models.generate_content(
    model="<gemini-model>",
    contents=prompt,
    config=types.GenerateContentConfig(
        response_mime_type="application/json",
        response_schema=MyModel,
        thinking_config=types.ThinkingConfig(thinking_level=types.ThinkingLevel.HIGH),
    ),
)
if not response.text:
    raise ValueError("Empty model response")
result = MyModel.model_validate_json(response.text)
```

## Gemini Developer API (Opt-In)

Separate endpoint and quotas (`https://generativelanguage.googleapis.com` with `x-goog-api-key` header, never query strings or logs).

Model listing checks auth, not inference.

- **Scope key**: Inject per process via secret store (never global `GEMINI_API_KEY` or `GOOGLE_API_KEY`), passing `enterprise=False` (`vertexai=False` on older SDKs) and explicit `api_key`.
- **Pin `v1` IDs**: Modern SDK defaults to `v1` without `-latest` aliases, so pin exact IDs or pass `HttpOptions(api_version="v1beta")`.
- **Disable logging**: Paid projects log payloads by default, so set `GenerateContentConfig(store=False)` (Developer API only) or disable logging in Logs and Datasets.

## Go SDK (`google.golang.org/genai`)

- Initialize with `genai.NewClient(ctx, &genai.ClientConfig{Backend: genai.BackendVertexAI, Project: project, Location: "global"})` using ADC (`BackendGeminiAPI` + `APIKey` only on explicit Developer API request).
- Pass bounded `context.WithTimeout`, `ThinkingConfig`, and `ResponseMIMEType: "application/json"` with `ResponseJsonSchema`, decoding into Go structs via `encoding/json/v2`.
- Pair with [go/api-client](../../go/references/api-client.md) timeouts and [go/observability](../../go/references/observability.md) logging.

## Documentation

- [Go Gen AI SDK](https://pkg.go.dev/google.golang.org/genai)

- [Agent Platform](https://docs.cloud.google.com/gemini/platform/models/start)
- [Models](https://docs.cloud.google.com/gemini/platform/models)
- [Locations](https://docs.cloud.google.com/gemini/platform/resources/locations)
- [Name changes](https://docs.cloud.google.com/gemini/platform/name-changes)
- [Release notes](https://docs.cloud.google.com/gemini-enterprise-agent-platform/release-notes)
- [Gen AI SDK](https://googleapis.github.io/python-genai/)
- [SDK releases](https://github.com/googleapis/python-genai/releases)
- [AI Studio keys](https://aistudio.google.com/docs/api-key)
- [AI Studio changelog](https://aistudio.google.com/docs/changelog)
