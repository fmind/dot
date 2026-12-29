---
name: observability
description: "Instrument Go services with log/slog (text dev, JSON prod) and opt-in OpenTelemetry OTLP tracing via otelhttp."
---

# Go Observability

Use standard `log/slog` (text locally, JSON in production) and opt-in OpenTelemetry OTLP when tracing earns its cost.

Shared two-boundary logging, Cloud Logging JSON fields, sampling, cardinality, and GenAI span rules live in [engineering/observability](../../engineering/references/observability.md).

## Structured Logging (`log/slog`)

- **Select handler once at startup**: Build `slog.NewTextHandler(os.Stderr, ...)` locally and `slog.NewJSONHandler(os.Stderr, ...)` in production.
- **Cloud Logging keys**: Map `LevelKey` to `"severity"` (`LevelWarn` to `"WARNING"`), `MessageKey` to `"message"`, and `TimeKey` to `"time"` via `ReplaceAttr`.
- **Trace correlation (`sloglint`)**: Call `InfoContext` and `ErrorContext` via `NewCloudTraceHandler` ([telemetry.go.template](foundation/templates/telemetry.go.template)).
- **Correlation fields**: `NewCloudTraceHandler` attaches `trace_id`, `span_id`, and Cloud Logging trace fields at the top level.
- **Library and test safety**: Never call `slog.SetDefault` in libraries, and pass `slog.New(slog.DiscardHandler)` plus `tracetest.NewInMemoryExporter()` in unit tests.

## Opt-In OpenTelemetry

- **Reuse starter**: Copy [telemetry.go.template](foundation/templates/telemetry.go.template) only when `OTEL_EXPORTER_OTLP_ENDPOINT` is set (no-op shutdown otherwise).
- **HTTP propagation**: Wrap `http.Handler` with `otelhttp.NewHandler` and outbound `http.Transport` with `otelhttp.NewTransport` for W3C `traceparent` headers.
- **Bounded export and shutdown**: Export over `http/protobuf` port `4318` with `otlptracehttp.WithTimeout(5*time.Second)`, flushing `shutdown(shutdownCtx)` on exit.
- **Trace sampling**: Use `sdktrace.ParentBased(sdktrace.TraceIDRatioBased(...))` controlled by `OTEL_TRACES_SAMPLER_ARG` (default `0.1`).
