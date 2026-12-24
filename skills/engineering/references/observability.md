---
name: observability
description: "Apply two-boundary error logging, Cloud Logging JSON fields, trace correlation, OTLP HTTP export, sampling, and cardinality bounds."
---

# Observability Contracts

Emit lean, vendor-neutral structured JSON logs and correlated traces without leaking secrets, PII, or unbounded metric labels.

## Two-Boundary Logging and Cloud Logging

- **Redacted external errors**: Return RFC 9457 `500` responses with `instance` and `trace_id` on HTTP, or safe recovery hints on CLIs, with zero tracebacks, SQL, or secrets.
- **Cloud Logging JSON schema**: Emit one JSON object per event using `severity`, `message`, and `time` on `stdout` or `stderr`.
- **Native severity promotion**: Cloud Logging promotes levels natively, since unstructured `stderr` lines default to `ERROR`.
- **Error Reporting grouping**: Emit `severity: ERROR` with stack frames or `@type: type.googleapis.com/google.devtools.clouderrorreporting.v1beta1.ReportedErrorEvent` so Cloud Error Reporting groups crashes cleanly.
- **Safe diagnostic fields**: Record `error_type`, `request_id`, `status`, `duration_ms`, and locals-free frames while never logging raw headers, tokens, prompts, request bodies, DSNs, or local variables.
- **Library boundary**: Reusable libraries never configure global loggers, root handlers, or telemetry SDKs.

## Tracing, OTLP, and GenAI Spans

- **Trace correlation fields**: Inject `trace_id`, `span_id`, and Cloud Logging's `logging.googleapis.com/trace`, `logging.googleapis.com/spanId`, and `logging.googleapis.com/trace_sampled`.
- **Trace joins**: These fields let logs join directly with traces.
- **Opt-in OTLP HTTP**: Enable OpenTelemetry OTLP export over `http/protobuf` port `4318` only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- **Bounded export and shutdown**: Cap exporter timeouts at roughly `5s`, bound queues so collector outages never block requests, and flush spans gracefully on shutdown.
- **GenAI privacy**: Emit `gen_ai.operation.name`, model, tokens, and tool names while setting `ADK_CAPTURE_MESSAGE_CONTENT_IN_SPANS=false` and unsetting `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT`.

## Sampling, Cardinality, and Tests

- **Production sampling**: Use `parentbased_traceidratio` in production and reserve 100% sampling for local development.
- **Low-cardinality metrics**: Never attach user IDs, raw URLs, prompts, error strings, or tool arguments as metric labels.
- **Hermetic telemetry tests**: Never point unit tests at a dead `127.0.0.1:4318` collector, using in-memory span exporters or discard handlers instead.

## Documentation

### External standards

- [Cloud Logging structured logs](https://docs.cloud.google.com/logging/docs/structured-logging)
- [OTLP exporter configuration](https://opentelemetry.io/docs/languages/sdk-configuration/otlp-exporter/)
- [GenAI semantic conventions](https://github.com/open-telemetry/semantic-conventions-genai/tree/main/docs/gen-ai)

### Companion guides

- [python/observability](../../python/references/observability.md)
- [go/observability](../../go/references/observability.md)
- [gcloud/cloud-run](../../gcloud/references/cloud-run/GUIDE.md)
