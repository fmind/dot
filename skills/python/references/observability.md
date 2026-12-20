---
name: observability
description: "Instrument Python services with structlog JSON, locals-free stack frames, and opt-in OpenTelemetry OTLP."
---

# Observability

Lean vendor-neutral Python telemetry: `structlog` JSON on stdout (0 transitive deps on `3.11+`), locals-free stack frames, lightweight `opentelemetry-api` correlation, and opt-in OTLP export. Shared two-boundary logging, Cloud Logging schema, sampling, cardinality, and GenAI rules live in [engineering/observability](../../engineering/references/observability.md). Libraries use stdlib `logging` plus `NullHandler` only ([library-maintenance](craft/references/library-maintenance.md)).

## Workflow

### 1. Start lean with JSON logs and trace correlation

- Lock `structlog` and `opentelemetry-api` (0 extra runtime deps on `3.14+`), starting from [telemetry.py](foundation/templates/telemetry.py).
- Emit one JSON line per event using `severity`, `message`, and `time` (Cloud Logging promotes those keys).

### 2. Apply two-boundary error logging

- Return redacted RFC 9457 `500` responses to callers while logging `error_type` plus locals-free `error_frames` (`dir/file.py:line:func`) on stdout JSON logs.
- Never set `show_locals=True` or log raw untrusted exception messages, headers, or secrets.

### 3. Opt into OTLP export only with a collector

- Keep OTLP under `[project.optional-dependencies] telemetry` (adds ~13 packages and ~250 ms cold start).
- **FastAPI (`0.143+`)**: Add `fastapi[opentelemetry]>=0.165.2`, keep `FastAPI(telemetry={"logs": False})`, and enable via `FASTAPI_OTEL_AUTO_CONFIGURE=true` plus `OTEL_EXPORTER_OTLP_ENDPOINT` (`http/protobuf` port `4318`, since `grpc` warns and exports nothing per [fastapi](fastapi/GUIDE.md)).
- **Other services**: Add `opentelemetry-sdk` plus `opentelemetry-exporter-otlp-proto-http` (`otlp-proto-grpc` only for port `4317`), wire only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, bound exporter `timeout=5`, and shut down off the event loop (`asyncio.to_thread`).

### 4. Correlate traces, GenAI spans, and verify on Cloud Run

- Rely on [telemetry.py](foundation/templates/telemetry.py) to inject `trace_id`, `span_id`, `trace_sampled`, and `logging.googleapis.com/trace` plus `spanId`.
- Emit `gen_ai.operation.name`, model, tokens, and tool names while suppressing prompt bodies via `ADK_CAPTURE_MESSAGE_CONTENT_IN_SPANS=false` and unsetting `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`.
- On Cloud Run, pair Google-built OTel Collector (`http/protobuf` -> `http://localhost:4318`) with ADC export and verify correlated logs.

```bash
gcloud logging read 'trace="projects/<project>/traces/<trace_id>"' \
  --project=<project> --freshness=1h --limit=20 \
  --format='json(timestamp,severity,textPayload,jsonPayload.message,trace,spanId)'
```

## Gotchas

- **Testing OTel without network stalls**: Never point unit tests at a dead `127.0.0.1:4318` collector (OTLP exporter shutdown retries add ~3s per test), using `InMemorySpanExporter` or a fake provider instead.
- **Sampling, cardinality, and resiliency**: Use `parentbased_traceidratio` in prod (100% dev only), never put user IDs, raw URLs, prompts, errors, or tool args in metric labels, and bound exporter queues and timeouts so collector outages never block requests.
- **HTTP instrumentors**: `opentelemetry-instrumentation-httpx` splits `HTTPXClientInstrumentor` and `HTTPX2ClientInstrumentor`.

## Documentation

- [OTel Python](https://opentelemetry.io/docs/languages/python/)
- [OTLP exporter config](https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/)
- [GenAI semantic conventions](https://github.com/open-telemetry/semantic-conventions-genai/tree/main/docs/gen-ai)
- [Cloud Logging structured logs](https://docs.cloud.google.com/logging/docs/structured-logging)
- [Google OTel Collector](https://docs.cloud.google.com/stackdriver/docs/instrumentation/google-built-otel)
- Upstream skills (`langfuse/skills`, `mlflow/skills`, `grafana/skills`): vet per [vendor-skills](../../agent-harnesses/references/vendor-skills.md)
- Companion skills: [engineering/observability](../../engineering/references/observability.md), [craft](craft/GUIDE.md), [fastapi](fastapi/GUIDE.md), [foundation](foundation/GUIDE.md), [cloud-run](../../gcloud/references/cloud-run/GUIDE.md), [performance](performance.md).
