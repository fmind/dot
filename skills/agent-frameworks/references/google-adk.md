---
name: google-adk
description: "Build Go-first Google ADK agents, workflows, tools, sessions, and A2A links."
---

# Google ADK

Primary GCP agent framework beyond direct [google-genai](google-genai.md), using ADC, explicit project, and `global` ([docs](https://adk.dev/)).

## Go SDK (`google.golang.org/adk/v2`, Primary)

- **Starter templates**: Copy [adk_go_main.go.template](../templates/adk_go_main.go.template) to `cmd/<slug>/main.go` and [adk_go_test.go.template](../templates/adk_go_test.go.template) to `cmd/<slug>/main_test.go`, layered onto [go/foundation](../../go/references/foundation/GUIDE.md).
- **Inspect live APIs**: Check current Go ADK constructors and launchers with `go doc google.golang.org/adk/v2/...` before coding.
- **Offline tool tests**: Unit-test every `functiontool` handler and env validation offline with zero network calls before running live sessions.
- **Keep launcher separate**: Keep ADK's `full.NewLauncher()` separate from `urfave/cli/v3` so launcher subcommands and flags stay intact.

```bash
go get google.golang.org/adk/v2 google.golang.org/genai
```

## Shared Guardrails & A2A

- **State prefixes**: Unprefixed is session-scoped, `user:` spans one user, `app:` spans all users (never secrets or PII), and `temp:` is invocation-local.
- **Workflows and isolation**: Use ADK `Workflow` graphs for deterministic orchestration and test two-user isolation with fakes.
- **Trajectory evals**: Grade trajectories with `adk eval --num_runs` per [evaluation](evaluation.md).
- **A2A delegation**: When exposing or calling cross-service A2A agents (`a2a-go` or `a2a-python`), enforce explicit HTTPS auth and SSRF egress checks.
- **A2A tasks**: Enforce task timeouts and persistent task stores, never in-memory state across replicas.

## Python SDK (`google-adk`, Client Fallback)

- Keep `google-adk` and `google-genai` aligned in `uv.lock`, preferring explicit code over `google-agents-cli` scaffolding.
- If invoking `google-agents-cli`, isolate it via `uv tool install` and pass `AGENTS_CLI_TELEMETRY=0 CI=1`.
- Never run `google-agents-cli` `login` or global `setup`, and inspect generated code before running tests.
- Vet project-scoped upstream ADK skills via [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
