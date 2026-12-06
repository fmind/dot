---
name: observability
description: "Instrument Python services with structlog JSON, locals-free stack frames, and opt-in OpenTelemetry OTLP."
---

# Observability

Lean vendor-neutral Python telemetry: `structlog` JSON on stdout (0 transitive deps on `3.11+`), two-boundary error logging with locals-free stack frames, trace correlation via lightweight `opentelemetry-api`, and **opt-in** OpenTelemetry OTLP export. Libraries use stdlib `logging` + `NullHandler` only ([library-maintenance](craft/references/library-maintenance.md)).

## Workflow

1. **Start lean (JSON logs + trace correlation)**: lock `structlog>=26.1.0` and `opentelemetry-api>=1.45.2` (0 extra runtime deps on `3.14+`), starting from [telemetry.py](foundation/templates/telemetry.py). Emit one JSON line per event using `severity`, `message`, and `time` (Cloud Logging promotes those exact keys, not `level`/`msg`).
1. **Apply two-boundary error logging**: return redacted RFC 9457 `500`s to callers, while logging `error_type` plus bounded locals-free `error_frames` (`dir/file.py:line:func` via `traceback.extract_tb`) on internal stdout JSON logs. Never enable `show_locals=True` and never log raw untrusted exception messages, headers, or secrets.
1. **Opt into OTLP export only when deploying with a collector**: OTLP HTTP export adds ~13 packages (`requests`, `urllib3`, `protobuf`, beta OTel pkgs) and ~250 ms cold start. Add it under `[project.optional-dependencies] telemetry`:
   - **FastAPI (`0.143+`)**: add `fastapi[opentelemetry]>=0.165.0`, keep `FastAPI(telemetry={"logs": False})` (blocks raw traceback/message log export), and enable via `FASTAPI_OTEL_AUTO_CONFIGURE=true` + `OTEL_EXPORTER_OTLP_ENDPOINT` (`http/protobuf` port `4318` is default, while `grpc` warns and exports nothing, per [fastapi](fastapi/GUIDE.md)).
   - **Other services**: add `opentelemetry-sdk` + `opentelemetry-exporter-otlp-proto-http` (switch to `otlp-proto-grpc` only when port `4317` is required), wire providers only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set, bound exporter timeouts (`timeout=5`), and shut down providers in lifespan `finally` blocks off the event loop (`asyncio.to_thread`).
1. **Correlate traces & GenAI spans**: [telemetry.py](foundation/templates/telemetry.py) injects `trace_id`, `span_id`, and `logging.googleapis.com/trace` + `spanId` whenever a valid span is active. On GenAI spans, emit `gen_ai.operation.name`, provider/model, token counts, and agent/tool names. Suppress prompt/completion capture by setting `ADK_CAPTURE_MESSAGE_CONTENT_IN_SPANS=false` and leaving `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT` unset (`EVENT_ONLY` still exports bodies as log events).
1. **Collector sidecar & verification**: on Cloud Run, pair Google-built OTel Collector (`http/protobuf` -> `http://localhost:4318`) with ADC export, and verify correlated logs:
   ```bash
   gcloud logging read 'trace="projects/<project>/traces/<trace_id>"' --project=<project> --freshness=1h --limit=20 --format='json(timestamp,severity,textPayload,jsonPayload.message,trace,spanId)'
   ```

## Gotchas & Upstream Skills

- **Testing OTel without network stalls**: never point unit tests at a dead `127.0.0.1:4318` collector (OTLP exporter shutdown retries add ~3s per test). Use `InMemorySpanExporter` or a fake provider.
- **Sampling, cardinality, & resiliency**: use `parentbased_traceidratio` in prod (100% dev only). Never put user IDs, raw URLs, prompts, errors, or tool args in metric labels, and bound exporter queues/timeouts so collector outages never block requests.
- **HTTP instrumentors**: `opentelemetry-instrumentation-httpx` splits `HTTPXClientInstrumentor` and `HTTPX2ClientInstrumentor`.
- Upstream (`langfuse/skills`, `mlflow/skills`, `grafana/skills`): install per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
- Docs: [OTel Python](https://opentelemetry.io/docs/languages/python/) · [OTLP](https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/) · [GenAI semconv](https://github.com/open-telemetry/semantic-conventions-genai/tree/main/docs/gen-ai) · [Cloud Logging](https://docs.cloud.google.com/logging/docs/structured-logging) · [Google OTel Collector](https://docs.cloud.google.com/stackdriver/docs/instrumentation/google-built-otel) · Companions: [craft](craft/GUIDE.md), [fastapi](fastapi/GUIDE.md), [foundation](foundation/GUIDE.md), [cloud-run](../../gcloud/references/cloud-run/GUIDE.md), [performance](performance.md).
