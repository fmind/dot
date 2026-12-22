---
name: observability
description: "Instrument Python services with structlog JSON, locals-free stack frames, and opt-in OpenTelemetry OTLP."
---

# Observability

Lean Python telemetry using `structlog` JSON on stdout, locals-free stack frames, `opentelemetry-api`, and opt-in OTLP export.

Shared two-boundary logging, Cloud Logging schema, sampling, cardinality, exporter resiliency, and GenAI privacy rules live in [engineering/observability](../../engineering/references/observability.md).

Libraries use stdlib `logging` plus `NullHandler` only per [library-maintenance](craft/references/library-maintenance.md).

## Workflow

### 1. Start lean with JSON logs and trace correlation

- **Minimal runtime deps**: Lock `structlog` and `opentelemetry-api` (zero extra runtime deps), starting from [telemetry.py](foundation/templates/telemetry.py).
- **Cloud Logging keys**: Emit one JSON line per event using `severity`, `message`, and `time`.

### 2. Apply Python two-boundary error logging

- **Locals-free frames**: Log `error_type` plus locals-free `error_frames` (`dir/file.py:line:func`) on stdout JSON logs while returning redacted RFC 9457 `500` responses.
- **No local dumps**: Never set `show_locals=True` or log raw untrusted exception strings, headers, or secrets.

### 3. Opt into OTLP export only with a collector

- **Optional extra**: Keep OTLP under `[project.optional-dependencies] telemetry` because it adds heavy runtime deps and cold-start overhead.
- **FastAPI native OTel**: Use `fastapi[opentelemetry]` keeping FastAPI and `opentelemetry-api` warning-free in `uv.lock`.
- **FastAPI flags**: Keep `FastAPI(telemetry={"logs": False})`, enable `FASTAPI_OTEL_AUTO_CONFIGURE=true`, and use `http/protobuf` port `4318` per [fastapi](fastapi/GUIDE.md).
- **Other services**: Add `opentelemetry-sdk` plus `opentelemetry-exporter-otlp-proto-http`, using `otlp-proto-grpc` only for port `4317`.
- **Graceful shutdown**: Wire export only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, bound `timeout=5`, and shut down off the event loop via `asyncio.to_thread`.

### 4. Correlate traces and verify on Cloud Run

- **`telemetry.py` fields**: [telemetry.py](foundation/templates/telemetry.py) always injects `trace_id` and `span_id` on valid spans.
- **GCP trace fields**: It injects `logging.googleapis.com/trace`, `logging.googleapis.com/spanId`, and `logging.googleapis.com/trace_sampled` only when `GOOGLE_CLOUD_PROJECT` is set (no top-level `trace_sampled`).
- **Cloud Run verification**: Pair Google-built OTel Collector at `http://localhost:4318` with ADC export and query correlated logs.

```bash
gcloud logging read 'trace="projects/<project>/traces/<trace_id>"' \
  --project=<project> --freshness=1h --limit=20 \
  --format='json(timestamp,severity,textPayload,jsonPayload.message,trace,spanId)'
```

## Gotchas

- **Test stalls**: Use `InMemorySpanExporter` or a fake provider in unit tests, since a dead `127.0.0.1:4318` collector adds ~3s shutdown retries per test.
- **HTTP instrumentors**: `opentelemetry-instrumentation-httpx` splits `HTTPXClientInstrumentor` and `HTTPX2ClientInstrumentor`.
- **Shared rules**: Follow [engineering/observability](../../engineering/references/observability.md) for `parentbased_traceidratio` sampling, low-cardinality metrics, bounded exporter queues, and GenAI prompt suppression.

## Documentation

- [OTel Python](https://opentelemetry.io/docs/languages/python/)
- [OTLP exporter config](https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/)
- [GenAI semantic conventions](https://github.com/open-telemetry/semantic-conventions-genai/tree/main/docs/gen-ai)
- [Cloud Logging structured logs](https://docs.cloud.google.com/logging/docs/structured-logging)
- [Google OTel Collector](https://docs.cloud.google.com/stackdriver/docs/instrumentation/google-built-otel)
- [vendor-skills](../../agent-harnesses/references/vendor-skills.md)
- [engineering/observability](../../engineering/references/observability.md)
- [craft](craft/GUIDE.md)
- [fastapi](fastapi/GUIDE.md)
- [foundation](foundation/GUIDE.md)
- [cloud-run](../../gcloud/references/cloud-run/GUIDE.md)
- [performance](performance.md)
