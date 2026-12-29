---
name: observability
description: "Instrument Python services with structlog JSON, locals-free stack frames, and opt-in OpenTelemetry OTLP."
---

# Observability

Lean Python telemetry using `structlog` JSON on stdout, locals-free stack frames, `opentelemetry-api`, and opt-in OTLP export.

Shared two-boundary logging, sampling, cardinality, exporter resiliency, and GenAI privacy rules live in [engineering/observability](../../engineering/references/observability.md).

Libraries attach stdlib `NullHandler` only per [foundation](foundation/GUIDE.md#library-maintenance-deltas).

## Workflow

### 1. Start lean with JSON logs and locals-free frames

- Lock `structlog` and `opentelemetry-api` (zero extra runtime deps), starting from [telemetry.py](foundation/templates/telemetry.py).
- Log `error_type` plus locals-free `error_frames` (`dir/file.py:line:func`) on stdout JSON logs while returning redacted RFC 9457 `500` responses.
- Never set `show_locals=True` or log raw untrusted exception strings, headers, or secrets.

### 2. Opt into OTLP export only with a collector

- Keep OTLP under `[project.optional-dependencies] telemetry` because it adds heavy runtime deps and cold-start overhead.
- Use `fastapi[opentelemetry]` keeping FastAPI and `opentelemetry-api` aligned in `uv.lock`.
- Enable `telemetry={"logs": False}`, `FASTAPI_OTEL_AUTO_CONFIGURE=true`, and `http/protobuf` port `4318` per [fastapi](fastapi/GUIDE.md).
- Other services add `opentelemetry-sdk` plus `opentelemetry-exporter-otlp-proto-http` (`otlp-proto-grpc` only for port `4317`).
- Wire export only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, bound `timeout=5`, and shut down off the event loop via `asyncio.to_thread`.

### 3. Correlate traces and verify on Cloud Run

- **`telemetry.py` fields**: [telemetry.py](foundation/templates/telemetry.py) emits `trace_id`, `span_id`, `logging.googleapis.com/spanId`, and `logging.googleapis.com/trace_sampled`.
- **GCP trace resource**: Only `logging.googleapis.com/trace` requires `GOOGLE_CLOUD_PROJECT`, and there is no top-level `trace_sampled` key.
- Pair Google-built OTel Collector at `http://localhost:4318` with ADC export and query correlated logs.

```bash
gcloud logging read 'trace="projects/<project>/traces/<trace_id>"' \
  --project=<project> --freshness=1h --limit=20 \
  --format='json(timestamp,severity,textPayload,jsonPayload.message,trace,spanId)'
```

## Gotchas

- **Test stalls**: Use `InMemorySpanExporter` or a fake provider in unit tests, since a dead `127.0.0.1:4318` collector adds ~3s shutdown retries per test.
- **HTTP instrumentors**: `opentelemetry-instrumentation-httpx` splits `HTTPXClientInstrumentor` and `HTTPX2ClientInstrumentor`.
