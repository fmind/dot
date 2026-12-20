---
name: observability
description: "Instrument Go services with log/slog (text dev, JSON prod) and opt-in OpenTelemetry OTLP tracing via otelhttp."
---

# Go Observability

Use standard `log/slog` everywhere, keeping human-readable text locally and structured JSON in production, and layer OpenTelemetry OTLP only when distributed tracing or metrics earn their dependency cost.

Shared two-boundary error logging, Cloud Logging fields, sampling, cardinality, and GenAI span rules live in [engineering/observability](../../engineering/references/observability.md).

## Structured Logging (`log/slog`)

- **Select handler once at startup**: Build `slog.NewTextHandler(os.Stderr, ...)` locally and `slog.NewJSONHandler(os.Stderr, ...)` in production, mapping `slog.LevelKey` to `"severity"`, `slog.MessageKey` to `"message"`, and `slog.TimeKey` to `"time"` via `HandlerOptions.ReplaceAttr` for Cloud Logging.
- **Context-aware calls (`sloglint`)**: Call `InfoContext`/`ErrorContext` with a handler reading `trace.SpanContextFromContext(ctx)` so `trace_id`, `span_id`, and `logging.googleapis.com/trace` attach automatically.
- **Zero secrets or PII**: Log safe keys (`error`, `request_id`, `status`, `duration_ms`), never raw request bodies, auth headers, tokens, or DSNs, and keep `slog.SetDefault` free of side effects inside libraries.
- **Hermetic unit tests**: Pass `slog.New(slog.DiscardHandler)` and `tracetest.NewInMemoryExporter()` in unit tests so tests never stall against dead collectors.

## Opt-In OpenTelemetry

- **Reuse starter**: Copy [telemetry.go.template](foundation/templates/telemetry.go.template) only when a service sets `OTEL_EXPORTER_OTLP_ENDPOINT` (no-op shutdown otherwise).
- **HTTP propagation**: Wrap `http.Handler` with `otelhttp.NewHandler` and outbound `http.Transport` with `otelhttp.NewTransport` so W3C `traceparent` headers propagate cleanly.
- **Always flush on exit**: Defer `shutdown(shutdownCtx)` with a bounded timeout during graceful shutdown so buffered spans drain before process exit.
- **OTLP HTTP default**: Export over `http/protobuf` (port `4318`) with `otlptracehttp.WithTimeout(5*time.Second)` and `sdktrace.ParentBased(sdktrace.TraceIDRatioBased(...))` sampling in production.

## Documentation

- [log/slog](https://pkg.go.dev/log/slog)
- [OpenTelemetry Go](https://opentelemetry.io/docs/languages/go/)
- Companion guides: [engineering/observability](../../engineering/references/observability.md), [foundation](foundation/GUIDE.md), [http-api](http-api/GUIDE.md), [performance](performance.md).
