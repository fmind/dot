---
name: genkit-go
description: "Build typed Go generative AI flows, tools, and HTTP endpoints with Firebase Genkit Go and Vertex AI."
---

# Genkit Go

Use `github.com/firebase/genkit/go` for typed Go generative flows, schema-backed tools, and `net/http` handlers without full multi-agent orchestration.

| Need                                         | Default Google Go choice                                           |
| :------------------------------------------- | :----------------------------------------------------------------- |
| Single calls or tiny bounded loops           | Direct `google.golang.org/genai` ([google-genai](google-genai.md)) |
| Typed app flows, tools, Firebase, Dev UI     | **Genkit Go** (`github.com/firebase/genkit/go`)                    |
| Autonomous multi-agent graphs, sessions, A2A | `google.golang.org/adk/v2` ([google-adk](google-adk.md))           |

## Guardrails

- **Vertex AI via ADC**: Initialize `googlegenai.VertexAI` with explicit `GOOGLE_CLOUD_PROJECT` and `GOOGLE_CLOUD_LOCATION` (never ambient fallback keys), switching to `GoogleAI` only on explicit request.
- **Private endpoints**: Mount `genkit.Handler(flow)` on `http.ServeMux` with explicit server timeouts, `http.MaxBytesHandler`, and private IAM per [go/http-api](../../go/references/http-api/GUIDE.md) and [cloud-run](../../gcloud/references/cloud-run/GUIDE.md).
- **Telemetry and live docs**: Disable prompt and response capture in prod OTel spans per [observability](../../engineering/references/observability.md), pin `genkit` CLI per project only, and inspect signatures with `go doc`.

## Documentation

- [Genkit Go Get Started](https://genkit.dev/docs/go/get-started/)
- [Genkit Go pkg.go.dev](https://pkg.go.dev/github.com/firebase/genkit/go)
- [Genkit GitHub](https://github.com/firebase/genkit)
- [google-genai](google-genai.md)
- [google-adk](google-adk.md)
