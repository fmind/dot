---
name: google-adk
description: "Build Google ADK agents, workflows, tools, and sessions."
---

# Google ADK

Primary GCP agent framework beyond [google-genai](google-genai.md), using ADC, explicit project, and `global`.

Use [agents-cli](agents-cli.md) only for Agent Runtime, Gateway, Terraform, or BigQuery scaffolds.

## Guardrails

- **Align versions**: Keep `google-adk` and `google-genai` aligned in lockfiles, and verify upstream skill claims against the locked SDK.
- **State prefixes**: Unprefixed is session-scoped, `user:` spans one user, `app:` spans all users (no secrets or PII), and `temp:` is invocation-local.
- **Graph workflows**: Use graph `Workflow` over deprecated `SequentialAgent`, `ParallelAgent`, and `LoopAgent`, and note `FunctionNode` defaults to `parameter_binding="state"`.
- **Offline tests and eval**: Test tools and two-user isolation offline with fakes, then run `adk eval --num_runs` and instrument per [observability](../../python/references/observability.md).
- **OTel GenAI spans**: ADK defaults to newer OTel GenAI semconv, so check `ADK_TELEMETRY_SCHEMA_VERSION_OPT_IN` when migrating legacy dashboards.

## Go SDK (`google.golang.org/adk/v2`)

- Layer [adk_go_main.go.template](../templates/adk_go_main.go.template) onto [go/foundation](../../go/references/foundation/GUIDE.md) and inspect installed APIs with `go doc`.

## Official Skills

- Vet project-scoped [google/adk-python skills](https://github.com/google/adk-python/tree/main/.agents/skills) (`adk-agent-builder`, `adk-debug`) or `google/agents-cli` via [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [ADK docs](https://adk.dev/)
- [Workflows](https://adk.dev/workflows/)
- [Python SDK](https://github.com/google/adk-python)
- [evaluation](evaluation/GUIDE.md)
