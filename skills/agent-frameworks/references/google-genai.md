---
name: google-genai
description: "Call Gemini on GCP Agent Platform (ADC) or Gemini Developer API with google-genai."
---

# Google Gen AI (`google-genai`)

Default to GCP Agent Platform with ADC, explicit project, and `global` (hosts, IAM, and SDK IDs still use `aiplatform`/`vertex`). Use Gemini Developer API (AI Studio key) only on explicit request, as no personal Google key is stored here. See [request contracts](request-contracts.md) for tiers, pricing, 1M window, `continuation_token`, implicit caching (`>= 4,096` tokens), and Office/ODF inputs.

## GCP Agent Platform (Default)

### 1. Pin project, location, and thinking

- Ask if project is unset, use `global`, pick a verified GA model ID (`gemini-helium` / `gemini-4-hydrogen` default, `gemini-4-neon` verified-enterprise step-up, `gemini-4-carbon`/`argon` frontier), and set `ThinkingConfig(thinking_level="HIGH")` (never a model-ID suffix).

### 2. Authenticate via ADC

- Run `dot login gcp`, which preserves scopes dropped by bare `gcloud auth application-default login` (`agents-cli login` overwrites scopes, see [agents-cli](agents-cli/GUIDE.md#gotchas)).
- Use attached SAs or impersonation in deployments and [gcloud](../../gcloud/SKILL.md) for IAM and APIs.
- If ADC is impossible and explicitly requested, inject an `aiplatform.googleapis.com`-restricted key via secret manager, `with-secret`, or `x-goog-api-key` (never `GOOGLE_API_KEY`, `GEMINI_API_KEY`, URLs, or mixed with ADC).

### 3. Build an explicit client (`3.9+`, `3.11+` latest)

- Pass `genai.Client(enterprise=True, project=project, location="global")` or `GOOGLE_GENAI_USE_ENTERPRISE=true` (`<1.74.0` uses `vertexai=True`), and never call bare `Client()` alongside exported API keys.
- SDK `3.0+` keeps `v1beta1`, uses `httpx2` for `HttpOptions`, adds Interactions tool retrieval in `3.6.0+`, and retries HTTP `529` by default with `service_tier` and `cache_control={"mode": "off"}` (`3.8`–`3.11`).
- Remember `global` routes via `https://aiplatform.googleapis.com` without regional residency guarantees, refresh ADC in memory without printing tokens, and classify auth, API, IAM, model-access, and quota failures separately.

## Async Patterns

- **Structured output (`client.aio`)**: Run inside an `asyncio` lifespan without wrapper frameworks.
- **Bounded thin tool loop**: For single-agent tool services, run a plain `async` loop with `AutomaticFunctionCallingConfig(disable=True)`, hard `max_turns`, token, and spend caps, wall-clock timeout, code-enforced tool auth, and typed Pydantic validation (~35 MiB on `google-genai` 3.x plus pure `httpx2`). Append `response.candidates[0].content` verbatim on tool-call turns so thought signatures stay intact.
- **Interactions API (`3.5+`)**: Use `client.aio.interactions.create(..., previous_interaction_id=...)` (or `background=True`) for long multi-step decodes, passing `store=False` when server-side state must be disabled (default is stored server-side).
- **Retries, batch, and OTel**: Wrap 429, 503, and network errors with bounded jittered retries per [api-client](../../python/references/api-client/GUIDE.md) (SDK retries HTTP `529` by default), pass `cache_control={"mode": "off"}` on single-turn calls ahead of Jan 12, 2027 cache-write billing (keep static prefixes first for implicit caching `>= 4,096` tokens), use `client.aio.batches.create(...)` for bulk jobs, and emit `gen_ai.*` spans without prompt or completion bodies ([observability](../../python/references/observability.md)).

```python
response = await client.aio.models.generate_content(
    model="gemini-4-hydrogen",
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

Separate endpoint and quotas (`https://generativelanguage.googleapis.com` with `x-goog-api-key` header, never query strings or logs). Note that model listing checks auth, not inference.

- **Scope key and pin backend**: Inject per process via app env var or secret store (never export global `GEMINI_API_KEY` or `GOOGLE_API_KEY`, and check standard-vs-authorization key rules on auth errors), passing `enterprise=False` (`<1.74.0`: `vertexai=False`) and explicit `api_key`.
- **Pin exact `v1` IDs**: SDK `3.0+` defaults to `v1`, omitting `-latest` aliases (`gemini-flash-latest`), so pin exact versions or pass `HttpOptions(api_version="v1beta")`.
- **Disable logging for customer data**: New paid-tier projects log generate, stream, and batch payloads by default since 2026-10-26, so set `GenerateContentConfig(store=False)` (Developer API only) or disable Generate Content API logging in Logs and Datasets.

## Documentation

- [Agent Platform](https://docs.cloud.google.com/gemini/platform/models/start)
- [Models](https://docs.cloud.google.com/gemini/platform/models)
- [Locations](https://docs.cloud.google.com/gemini/platform/resources/locations)
- [Name changes](https://docs.cloud.google.com/gemini/platform/name-changes)
- [Agent Platform release notes](https://docs.cloud.google.com/gemini-enterprise-agent-platform/release-notes)
- [Gen AI SDK](https://googleapis.github.io/python-genai/) ([releases](https://github.com/googleapis/python-genai/releases))
- [AI Studio keys](https://aistudio.google.com/docs/api-key) ([changelog](https://aistudio.google.com/docs/changelog))
