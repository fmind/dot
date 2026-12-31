---
name: google-genai
description: "Call Gemini on GCP Agent Platform (ADC) or Developer API in Go (primary) and Python."
---

# Google Gen AI (`google.golang.org/genai` / `google-genai`)

Default to **GCP Agent Platform** with ADC, explicit project, and `global` (`aiplatform`/`vertex` hosts and IAM).

Use Gemini Developer API only on explicit request, as no personal Google key is stored here.

Docs: [Go SDK](https://pkg.go.dev/google.golang.org/genai), [Python SDK](https://googleapis.github.io/python-genai/), [Agent Platform models](https://docs.cloud.google.com/gemini/platform/models).

## Go SDK (`google.golang.org/genai`, primary)

- **Authenticate explicitly**: Use ADC (`gcloud auth application-default login` locally, attached SA in deploys).
- **Explicit client config**: Pass `Project`, `Location: "global"`, and `Backend` (`go doc google.golang.org/genai.Backend`) to `genai.NewClient`.
- **Bounded calls**: Wrap every call in `context.WithTimeout` and pass `ThinkingConfig` per the live catalog.
- **Typed schemas**: Set `ResponseJsonSchema` and decode responses with `encoding/json/v2`.
- **Tool loops**: Preserve full model `Content` parts (including thought signatures) on tool turns, enforcing explicit `maxTurns` and spend caps in Go.
- **Retries**: Wrap `429`/`503` retries per [go/http-api](../../go/references/http-api.md#hardened-outbound-clients).
- **Prefix caching**: Implicit prefix caching applies automatically (disable cache writes on single-turn calls when write fees apply).
- **Native media**: Check native document/media support in the live catalog before building custom parsers.

```bash
go get google.golang.org/genai
```

## Shared Gemini invariants

- **Thinking config**: Pass `ThinkingConfig` per the live model catalog rather than model-ID suffixes.
- **Sampling knobs**: Custom `temperature`, `top_p`, and `top_k` are ignored on reasoning-tuned Gemini models.
- **Residency**: `global` has no regional residency guarantee, so pick a specific region when client compliance requires it.
- **Developer API (opt-in)**: Inject a scoped key per process via `x-goog-api-key` (never query strings or logs) and pin explicit model IDs.
- **Payload logging**: Disable payload logging (`store=False` or AI Studio settings) on paid Developer API projects.

## Python SDK (`google-genai`, client fallback)

- Build an explicit `genai.Client(enterprise=True, project=project, location="global")`, never bare `Client()`.
- On Developer API, pass `enterprise=False` with an explicit `api_key`.
- Run `client.aio` inside an `asyncio` lifespan with automatic function calling disabled.
- Validate non-empty `response.text` with Pydantic `model_validate_json` and wrap `429`/`503` retries per [python/craft](../../python/references/craft.md#asyncio-http-clients--pydantic).
- Use `client.aio.batches.create(...)` for bulk jobs and `store=False` when server-side interaction state must stay off.
