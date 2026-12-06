---
name: google-adk
description: "Build Google ADK agents, workflows, tools, and sessions."
---

# Google ADK

Primary GCP agent framework (beyond single calls or bounded thin loops in [google-genai](google-genai.md)): layer `'google-adk>=2.15.1'` onto the [Python foundation](../../python/references/foundation/references/bootstrap.md) (Python `3.14` / `3.15` compatible standalone) and serve on [Cloud Run](../../gcloud/references/cloud-run/GUIDE.md) via `adk api_server` or FastAPI + `Runner`. Use [agents-cli](agents-cli/GUIDE.md) only when opting into enterprise Agent Runtime / Agent Gateway / Terraform / BigQuery analytics scaffolds.

## Workflow

1. **Bootstrap or inspect**: for new ADK services, install `'google-adk>=2.15.1'` per [agent-frameworks](../SKILL.md#workflow) on the [Python foundation](../../python/references/foundation/references/bootstrap.md) (or keep existing `agents-cli` layout, locked SDK, model, tools, and session service intact).
1. **Match SDK version**: verify upstream skill assumptions against the locked ADK version.
1. **Set the runtime contract**: use a single agent unless orchestration is needed. Otherwise build a graph `Workflow` (`google.adk.workflow`), since ADK 2 deprecates `SequentialAgent`, `ParallelAgent`, and `LoopAgent` (all emit `DeprecationWarning` at instantiation, breaking `-W error`, and `Workflow` cannot yet be an `LlmAgent` sub-agent). Align app, user, and session IDs across runner and session service.
1. **Wire narrow tools**: define `root_agent` in `src/<package>/agent.py` (`app/agent.py` in existing `agents-cli` repos). Give tools full type hints, clear docstrings, bounded I/O, explicit errors, and code-enforced authorization/idempotency while keeping business logic in testable modules and prompts in source. Use `BaseEnvironment` (`EnvironmentScope.USER` / `SESSION`) for isolated sandboxes and `adk generate_agent_card` for stable A2A exposure.
1. **Handle events and state**: consume the runner event stream (separating tool calls, errors, empty/non-text parts, and final responses) and mutate state via tool/callback context or service events so deltas persist.
1. **Test and evaluate**: test tool functions and two-user session isolation offline with fake models/streams. Reuse native `adk eval --num_runs` (`2.15+` computes `pass@k`, `pass^k`, and `tool_parameter_match`) or [agents-cli](agents-cli/GUIDE.md) within authorized access and budget, and wire traces per [observability](../../python/references/observability.md).

## Gotchas

- **`google-genai<3` cap in `2.15.1`**: PyPI `google-adk==2.15.1` still caps `google-genai>=2.34,<3` (pulling legacy `httpx` plus prerelease `opentelemetry-semantic-conventions`, while upstream `main` widened to `<4`). Never pair unpinned `google-adk` with `google-genai>=3.0` (silently backtracks ADK to `1.1.1`).
- **`FunctionNode` binding**: `FunctionNode` defaults to `parameter_binding="state"`, not upstream node output. Pass `parameter_binding="node_input"` to receive upstream output, and mutate `ctx.state` explicitly (returned dicts do not auto-merge).
- **State prefixes set scope**: unprefixed is session-scoped, `user:` spans a user's sessions, `app:` spans users, and `temp:` is invocation-local. Keep user secrets/PII out of `app:`. In-memory sessions reset on restart.
- **Callbacks alter control flow**: verify installed signatures and test both continue and short-circuit returns.
- **Generator vs SDK Python range**: standalone `google-adk>=2.15.1` runs on Python `3.14` and `3.15`, while `agents-cli` scaffolds still cap `<3.14`. Keep the scaffold constraint until verified compatible.
- **ADK 2.13 span rename**: telemetry defaults to OTel GenAI semconv 1.44 and drops `call_llm`. Update queries/dashboards or set `ADK_TELEMETRY_SCHEMA_VERSION_OPT_IN=otel_semconv_1_36` during migration (supported through at least 2027-03-31).
- **Skip contributor skills**: do not install upstream repo-maintenance or sample skills into consumer apps.

## Official Skills

Use `google/agents-cli` skills via [agents-cli](agents-cli/GUIDE.md), or for standalone ADK discover [google/adk-python skills](https://github.com/google/adk-python/tree/main/.agents/skills) (`adk-agent-builder`, `adk-debug`) with `DISABLE_TELEMETRY=1 npx --yes skills@<version> add google/adk-python --list --json` per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Session state](https://adk.dev/sessions/state/) · [Runtime](https://adk.dev/runtime/) · [Workflows](https://adk.dev/workflows/)
- [ADK docs](https://adk.dev/) · [Python SDK](https://github.com/google/adk-python) · [Google CLI and skills](https://github.com/google/agents-cli)
- Releases: [adk-python](https://github.com/google/adk-python/releases) · [changelog](https://github.com/google/adk-python/blob/main/CHANGELOG.md)
- Companion skills: [agents-cli](agents-cli/GUIDE.md), [evaluation](evaluation/GUIDE.md), [python/foundation](../../python/references/foundation/GUIDE.md).
