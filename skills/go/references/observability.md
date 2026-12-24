---
name: observability
description: "Instrument Go services with log/slog (text dev, JSON prod) and opt-in OpenTelemetry OTLP tracing via otelhttp."
---

# Go Observability

Use standard `log/slog` everywhere, keeping text locally and JSON in production, and layer OpenTelemetry OTLP only when distributed tracing or metrics earn their cost.

Shared two-boundary error logging, Cloud Logging fields, sampling, cardinality, and GenAI span rules live in [engineering/observability](../../engineering/references/observability.md).

## Structured Logging (`log/slog`)

- **Select handler once at startup**: Build `slog.NewTextHandler(os.Stderr, ...)` locally and `slog.NewJSONHandler(os.Stderr, ...)` in production.
- **Map Cloud Logging keys**: Use `HandlerOptions.ReplaceAttr` to map `slog.LevelKey` to `"severity"` (mapping `slog.LevelWarn` to `"WARNING"`), `slog.MessageKey` to `"message"`, and `slog.TimeKey` to `"time"`.
- **Context-aware calls (`sloglint`)**: Call `InfoContext` and `ErrorContext` wrapped with `NewCloudTraceHandler` from [telemetry.go.template](foundation/templates/telemetry.go.template).
- **Trace correlation fields**: It attaches `trace_id`, `span_id`, `logging.googleapis.com/trace`, `logging.googleapis.com/spanId`, and `logging.googleapis.com/trace_sampled`.
- **Zero secrets or PII**: Log safe keys (`error`, `request_id`, `status`, `duration_ms`), never bodies, auth headers, tokens, or DSNs, and keep `slog.SetDefault` out of libraries.
- **Hermetic unit tests**: Pass `slog.New(slog.DiscardHandler)` and `tracetest.NewInMemoryExporter()` in unit tests so runs never stall against dead collectors.

## Opt-In OpenTelemetry

- **Reuse starter**: Copy [telemetry.go.template](foundation/templates/telemetry.go.template) only when a service sets `OTEL_EXPORTER_OTLP_ENDPOINT` (no-op shutdown otherwise).
- **HTTP propagation**: Wrap `http.Handler` with `otelhttp.NewHandler` and outbound `http.Transport` with `otelhttp.NewTransport` to propagate W3C `traceparent` headers.
- **Always flush on exit**: Defer `shutdown(shutdownCtx)` with a bounded timeout during graceful shutdown so buffered spans drain before exit.
- **OTLP HTTP default**: Export over `http/protobuf` (port `4318`) with `otlptracehttp.WithTimeout(5*time.Second)`.
- **Trace sampling**: Use `sdktrace.ParentBased(sdktrace.TraceIDRatioBased(...))` controlled by `OTEL_TRACES_SAMPLER_ARG` (default `0.1`).

## Documentation

- [log/slog](https://pkg.go.dev/log/slog)
- [OpenTelemetry Go](https://opentelemetry.io/docs/languages/go/)
- [engineering/observability](../../engineering/references/observability.md)
- [foundation](foundation/GUIDE.md)
- [http-api](http-api/GUIDE.md)
- [performance](performance.md)
