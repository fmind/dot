---
name: genkit-go
description: "Build typed Go generative AI flows, tools, and HTTP endpoints with Firebase Genkit Go and Vertex AI."
---

# Genkit Go

Use `github.com/firebase/genkit/go` for Go applications that embed typed generative flows, schema-backed tools, and `net/http` flow endpoints without full multi-agent orchestration.

| Need                                         | Default Google Go choice                                           |
| :------------------------------------------- | :----------------------------------------------------------------- |
| Single calls or tiny bounded loops           | Direct `google.golang.org/genai` ([google-genai](google-genai.md)) |
| Typed app flows, tools, Firebase, Dev UI     | **Genkit Go** (`github.com/firebase/genkit/go`)                    |
| Autonomous multi-agent graphs, sessions, A2A | `google.golang.org/adk/v2` ([google-adk](google-adk.md))           |

## Defaults

### 1. Vertex AI via ADC by default

- Initialize with `&googlegenai.VertexAI{ProjectID: project, Location: location}` using ADC and explicit `GOOGLE_CLOUD_PROJECT` and `GOOGLE_CLOUD_LOCATION` (never ambient fallback keys).
- Switch to `&googlegenai.GoogleAI{}` with a `dot secret`-scoped key only when the Gemini Developer API is explicitly requested.

### 2. Wire typed flows and tools onto `net/http`

- Let Genkit derive JSON schemas from plain Go structs via `genkit.DefineTool` and `genkit.DefineFlow`.
- Mount `genkit.Handler(flow)` directly on `http.ServeMux` with explicit `http.Server` timeouts, `http.MaxBytesReader`, and private Cloud Run IAM per [go/http-api](../../go/references/http-api/GUIDE.md) and [cloud-run](../../gcloud/references/cloud-run/GUIDE.md).

```go
package main

import (
	"context"
	"net/http"
	"os"
	"time"

	"github.com/firebase/genkit/go/ai"
	"github.com/firebase/genkit/go/genkit"
	"github.com/firebase/genkit/go/plugins/googlegenai"
)

type SummaryInput struct {
	Text string `json:"text"`
}

func main() {
	ctx := context.Background()
	g := genkit.Init(ctx,
		genkit.WithPlugins(&googlegenai.VertexAI{
			ProjectID: os.Getenv("GOOGLE_CLOUD_PROJECT"),
			Location:  os.Getenv("GOOGLE_CLOUD_LOCATION"),
		}),
		genkit.WithDefaultModel("vertexai/<model-id>"),
	)
	summarize := genkit.DefineFlow(g, "summarize", func(ctx context.Context, in SummaryInput) (string, error) {
		resp, err := genkit.Generate(ctx, g, ai.WithPrompt("Summarize: %s", in.Text))
		if err != nil {
			return "", err
		}
		return resp.Text(), nil
	})
	mux := http.NewServeMux()
	mux.HandleFunc("POST /v1/summarize", genkit.Handler(summarize))
	srv := &http.Server{
		Addr:              ":" + os.Getenv("PORT"),
		Handler:           http.MaxBytesHandler(mux, 1<<20),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	_ = srv.ListenAndServe()
}
```

## Gotchas

- **Keep flow endpoints private**: Never expose `genkit.Handler` unauthenticated on public Cloud Run, because every request triggers billable model calls.
- **Verify live APIs**: Check installed signatures with `go doc github.com/firebase/genkit/go/genkit` because Genkit Go evolves rapidly.
- **Scope the CLI per project**: Pin the `genkit` CLI only in projects that use the local Developer UI, never in global dotfiles.
- **Protect prompt data in telemetry**: Disable prompt and response capture in production OpenTelemetry spans per [observability](../../engineering/references/observability.md).

## Documentation

- [Genkit Go Get Started](https://genkit.dev/docs/go/get-started/)
- [Genkit Go pkg.go.dev](https://pkg.go.dev/github.com/firebase/genkit/go)
- [Genkit GitHub](https://github.com/firebase/genkit)
- [google-genai](google-genai.md)
- [google-adk](google-adk.md)
