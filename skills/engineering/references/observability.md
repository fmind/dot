---
name: observability
description: "Apply two-boundary error logging, Cloud Logging JSON fields, trace correlation, OTLP HTTP export, sampling, and cardinality bounds."
---

# Observability Contracts

Emit vendor-neutral structured JSON logs and correlated traces without leaking secrets, PII, or unbounded metric labels.

## Two-Boundary Logging and Cloud Logging

- **Redacted external errors**: Return RFC 9457 `500` responses with `instance` and `trace_id` on HTTP, or safe CLI recovery hints, without tracebacks, SQL, or secrets.
- **Cloud Logging JSON schema**: Emit JSON events with `severity`, `message`, and `time` ([structured logs](https://docs.cloud.google.com/logging/docs/structured-logging)) so Cloud Logging promotes levels.
- **Error Reporting grouping**: Emit `severity: ERROR` with stack frames or `@type: type.googleapis.com/google.devtools.clouderrorreporting.v1beta1.ReportedErrorEvent`.
- **Safe diagnostic fields**: Log `error_type`, `request_id`, `status`, `duration_ms`, and locals-free frames, never headers, tokens, prompts, bodies, or DSNs.
- **Library boundary**: Reusable libraries never configure global loggers, root handlers, or telemetry SDKs.

## Tracing, OTLP, and GenAI Spans

- **Trace correlation fields**: Inject `trace_id`, `span_id`, `logging.googleapis.com/trace`, `spanId`, and `trace_sampled` so logs join with traces.
- **Opt-in OTLP HTTP**: Export OpenTelemetry over `http/protobuf` port `4318` only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set.
- **Bounded export and shutdown**: Cap exporter timeouts near `5s`, bound queues so collector outages never block requests, and flush spans on shutdown.
- **GenAI privacy**: Emit `gen_ai.operation.name`, model, tokens, and tool names with `ADK_CAPTURE_MESSAGE_CONTENT_IN_SPANS=false`.
- **Disable content capture**: Leave `OTEL_INSTRUMENTATION_GENAI_CAPTURE_MESSAGE_CONTENT` unset.

## Sampling, Cardinality, and Tests

- **Production sampling**: Use `parentbased_traceidratio` in production and reserve 100% sampling for local development.
- **Low-cardinality metrics**: Never attach user IDs, raw URLs, prompts, error strings, or tool arguments as metric labels.
- **Hermetic telemetry tests**: Use in-memory span exporters or discard handlers instead of pointing unit tests at a dead `127.0.0.1:4318` collector.
