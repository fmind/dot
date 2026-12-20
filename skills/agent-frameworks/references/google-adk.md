---
name: google-adk
description: "Build Google ADK agents, workflows, tools, and sessions."
---

# Google ADK

Primary GCP agent framework beyond single calls or bounded thin loops in [google-genai](google-genai.md). Layer `'google-adk>=2.17.1'` onto the [Python foundation](../../python/references/foundation/references/bootstrap.md) (Python `3.14` and `3.15` compatible standalone) and serve on [Cloud Run](../../gcloud/references/cloud-run/GUIDE.md) via `adk api_server` or FastAPI plus `Runner`. Use [agents-cli](agents-cli/GUIDE.md) only for enterprise Agent Runtime, Gateway, Terraform, or BigQuery scaffolds.

## Workflow

### 1. Bootstrap and match SDK version

- Install `'google-adk>=2.17.1'` per [agent-frameworks](../SKILL.md#workflow) on the [Python foundation](../../python/references/foundation/references/bootstrap.md), or preserve an existing `agents-cli` layout.
- Verify any upstream skill assumptions against the locked ADK version.

### 2. Set the runtime contract

- Start with a single agent, and when orchestration is earned, build a graph `Workflow` (`google.adk.workflow`) aligning app, user, and session IDs across runner and session service.
- Avoid ADK 2 deprecated `SequentialAgent`, `ParallelAgent`, and `LoopAgent` (emit `DeprecationWarning` under `-W error`), and note `Workflow` cannot yet be an `LlmAgent` sub-agent.

### 3. Wire narrow tools and handle events

- Define `root_agent` in `src/<package>/agent.py` (`app/agent.py` in `agents-cli` repos) with full type hints, bounded I/O, explicit errors, and code-enforced auth and idempotency. Use `BaseEnvironment` (`EnvironmentScope.USER`/`SESSION`, releasing with `release()`) for sandboxes, `ClassifierNode` for routing, `to_mcp_server(app)` for full-App MCP export, and `adk generate_agent_card` for A2A exposure.
- Consume the runner event stream separating tool calls, errors, empty or non-text parts, and final responses, and mutate state via tool or callback context or service events so deltas persist.

### 4. Test and evaluate offline first

- Test tool functions and two-user session isolation offline with fake models and streams.
- Reuse `adk eval --num_runs` (`pass@k`, `pass^k`, `tool_parameter_match`) or [agents-cli](agents-cli/GUIDE.md) within budget, and wire traces per [observability](../../python/references/observability.md).

## Gotchas

- **`google-genai` 3.x support (`2.16+` / `2.17.1+`)**: `google-adk>=2.16.0` supports `google-genai>=2.34,<4` (still pulling `httpx>=0.27,<1`), `2.16.1` adds Gemini 4 Live support and automatic mTLS/SA token reload on 401, and `2.17.1` adds security hardening and unversioned Gemini resolution. Never pair unpinned `google-adk` with `google-genai>=3.0` on older `<2.16` locks (backtracks to `1.1.1`).
- **`FunctionNode` binding**: Defaults to `parameter_binding="state"`, not upstream node output, so pass `parameter_binding="node_input"` for upstream output and mutate `ctx.state` explicitly.
- **State prefixes set scope**: Unprefixed is session-scoped, `user:` spans a user's sessions, `app:` spans users, and `temp:` is invocation-local. Keep user secrets and PII out of `app:`, and remember in-memory sessions reset on restart.
- **Callbacks and Python range**: Verify installed callback signatures and test both continue and short-circuit returns. Standalone `google-adk>=2.16` runs on Python `3.14` and `3.15`, whereas `agents-cli` scaffolds must be checked before lifting their Python cap.
- **ADK 2.13 span rename**: Telemetry defaults to OTel GenAI semconv 1.44 and drops `call_llm`, so update dashboards or set `ADK_TELEMETRY_SCHEMA_VERSION_OPT_IN=otel_semconv_1_36` during migration (supported through at least 2027-03-31).
- **Skip contributor skills**: Do not install upstream repo-maintenance or sample skills into consumer apps.

## Go SDK (`google.golang.org/adk/v2`)

- Layer [adk_go_main.go.template](../templates/adk_go_main.go.template) onto [go/foundation](../../go/references/foundation/GUIDE.md) using `llmagent.New`, `functiontool.New`, `gemini.NewModel`, and `full.NewLauncher()` (which owns its own CLI flags and env vars).
- Inspect exact installed APIs via `go doc` before coding, since ADK Go v2 evolves rapidly alongside `google-genai`.

## Official Skills

- Use `google/agents-cli` skills via [agents-cli](agents-cli/GUIDE.md), or discover standalone [google/adk-python skills](https://github.com/google/adk-python/tree/main/.agents/skills) (`adk-agent-builder`, `adk-debug`) per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

```bash
DISABLE_TELEMETRY=1 npx --yes skills@<version> add google/adk-python --list --json
```

## Documentation

- [ADK docs](https://adk.dev/)
- [Session state](https://adk.dev/sessions/state/)
- [Runtime](https://adk.dev/runtime/)
- [Workflows](https://adk.dev/workflows/)
- [Python SDK](https://github.com/google/adk-python) ([releases](https://github.com/google/adk-python/releases), [changelog](https://github.com/google/adk-python/blob/main/CHANGELOG.md))
- [Google CLI and skills](https://github.com/google/agents-cli)
- Companion skills: [agents-cli](agents-cli/GUIDE.md), [evaluation](evaluation/GUIDE.md), [python/foundation](../../python/references/foundation/GUIDE.md).
