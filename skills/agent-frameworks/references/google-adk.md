---
name: google-adk
description: "Build Google ADK agents, workflows, tools, and sessions."
---

# Google ADK

Primary GCP agent framework beyond [google-genai](google-genai.md), served on [Cloud Run](../../gcloud/references/cloud-run/GUIDE.md) via `adk api_server` or FastAPI plus `Runner`.

Use [agents-cli](agents-cli/GUIDE.md) only for Agent Runtime, Gateway, Terraform, or BigQuery scaffolds.

## Workflow

### 1. Bootstrap and match SDK version

- Layer `'google-adk'` onto [python/foundation bootstrap](../../python/references/foundation/references/bootstrap.md) per [agent-frameworks](../SKILL.md#workflow), or keep an existing `agents-cli` layout.
- Check upstream skill claims against the locked ADK version.

### 2. Set the runtime contract

- Start with one agent, then use graph `Workflow` (`google.adk.workflow`) aligning app, user, and session IDs across runner and session service.
- Skip deprecated `SequentialAgent`, `ParallelAgent`, and `LoopAgent` (`DeprecationWarning` under `-W error`), and note `Workflow` cannot yet be an `LlmAgent` sub-agent.

### 3. Wire narrow tools and handle events

- Define `root_agent` in `src/<package>/agent.py` (`app/agent.py` in `agents-cli`) with strict types, bounded I/O, explicit errors, and code-enforced auth and idempotency.
- Optional primitives: `BaseEnvironment` (`EnvironmentScope.USER`/`SESSION`, call `release()`), `ClassifierNode`, `to_mcp_server(app)`, and `adk generate_agent_card`.
- Separate tool calls, errors, non-text parts, and final responses when consuming events, mutating state via context or service events.

### 4. Test and evaluate offline first

- Test tools and two-user isolation offline with fake models and streams.
- Reuse `adk eval --num_runs` (`pass@k`, `pass^k`, `tool_parameter_match`) or [agents-cli](agents-cli/GUIDE.md), wiring traces per [observability](../../python/references/observability.md).

## Gotchas

### SDK versions and runtime

- **`google-genai` compatibility**: Keep `google-adk` and `google-genai` aligned in `uv.lock` (check `google-adk` release notes before jumping major `google-genai` versions).
- **Avoid backtracking**: Never pair unpinned `google-adk` with an incompatible `google-genai` major on older lockfiles.
- **Python range**: Check `agents-cli` scaffold Python bounds before lifting their `requires-python` cap.
- **`FunctionNode` binding**: Defaults to `parameter_binding="state"`, so pass `parameter_binding="node_input"` for upstream output and mutate `ctx.state` explicitly.

### State, callbacks, and telemetry

- **State prefixes**: Unprefixed is session-scoped, `user:` spans a user's sessions, `app:` spans users (no secrets/PII), and `temp:` is invocation-local.
- **In-memory sessions**: In-memory sessions reset on restart.
- **Callbacks**: Check installed signatures and test continue and short-circuit returns.
- **OTel GenAI spans**: ADK defaults to newer OTel GenAI semconv (dropping `call_llm`), so update dashboards or check `ADK_TELEMETRY_SCHEMA_VERSION_OPT_IN` for legacy compatibility.

## Go SDK (`google.golang.org/adk/v2`)

- Layer [adk_go_main.go.template](../templates/adk_go_main.go.template) onto [go/foundation](../../go/references/foundation/GUIDE.md) using `llmagent.New`, `functiontool.New`, `gemini.NewModel`, and `full.NewLauncher()`.
- Inspect installed APIs via `go doc`, as ADK Go v2 evolves rapidly with `google-genai`.

## Official Skills

- Use `google/agents-cli` via [agents-cli](agents-cli/GUIDE.md) or [google/adk-python skills](https://github.com/google/adk-python/tree/main/.agents/skills) (`adk-agent-builder`, `adk-debug`) per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).
- Skip repo-maintenance or sample skills in consumer apps.

## Documentation

- [ADK docs](https://adk.dev/)
- [Session state](https://adk.dev/sessions/state/)
- [Runtime](https://adk.dev/runtime/)
- [Workflows](https://adk.dev/workflows/)
- [Python SDK](https://github.com/google/adk-python)
- [SDK releases](https://github.com/google/adk-python/releases)
- [SDK changelog](https://github.com/google/adk-python/blob/main/CHANGELOG.md)
- [google/agents-cli](https://github.com/google/agents-cli)
- [agents-cli](agents-cli/GUIDE.md)
- [evaluation](evaluation/GUIDE.md)
- [python/foundation](../../python/references/foundation/GUIDE.md)
