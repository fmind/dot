---
name: google-adk
description: "Build Google ADK agents, workflows, tools, sessions, and opt-in agents-cli scaffolds."
---

# Google ADK

Primary GCP agent framework beyond [google-genai](../google-genai.md), using ADC, explicit project, and `global`.

## Guardrails

- **Align versions**: Keep `google-adk` and `google-genai` aligned in lockfiles, and verify upstream skill claims against the locked SDK.
- **State prefixes**: Unprefixed is session-scoped, `user:` spans one user, `app:` spans all users (no secrets or PII), and `temp:` is invocation-local.
- **Graph workflows**: Use graph `Workflow` over deprecated `SequentialAgent`, `ParallelAgent`, and `LoopAgent`, and note `FunctionNode` defaults to `parameter_binding="state"`.
- **Offline tests and eval**: Test tools and two-user isolation offline with fakes, then run `adk eval --num_runs` and instrument per [observability](../../../python/references/observability.md) or [go/observability](../../../go/references/observability.md).
- **OTel GenAI spans**: ADK defaults to newer OTel GenAI semconv, so check `ADK_TELEMETRY_SCHEMA_VERSION_OPT_IN` when migrating legacy dashboards.

## Go SDK (`google.golang.org/adk/v2`)

- Layer [adk_go_main.go.template](templates/adk_go_main.go.template) onto [go/foundation](../../../go/references/foundation/GUIDE.md) and inspect installed APIs with `go doc`.

## Agents CLI (Opt-In)

Use `google-agents-cli` only for Agent Runtime, Gateway, Terraform, or BigQuery scaffolds. `dot` exports `AGENTS_CLI_TELEMETRY=0` globally, and scripted runs must pass `CI=1`.

- **Isolate and dry-run**: Install pinned via `uv tool install` (never inside app deps), audit `cryptography` and `pyopenssl`, and preview `scaffold upgrade|enhance` and `deploy` with `--dry-run`.
- **Env and imports**: Keep `GOOGLE_GENAI_USE_ENTERPRISE=true` (never `GOOGLE_GENAI_USE_VERTEXAI`), unmask lint ignores, and inspect generated `app/agent.py` statically before offline tests (can call BigQuery on import).
- **Avoid `setup` and `login`**: `setup` installs globally (use [vendor-skills](../../../agent-harnesses/references/vendor-skills.md)).
- `login` overwrites ADC scopes, so use `dot login gcp` per [request-contracts](../request-contracts.md).
- **Hidden side effects**: Without `CI=1` it runs `npx -y skills`.
- `scaffold enhance` copies `.env` into `~/.agents-cli/backups/` even on `--dry-run`, so harden generated workflows to SHA-pinned actions per [threat-model](../../../code-security/references/threat-model.md).

## Official Skills

- Vet project-scoped [google/adk-python skills](https://github.com/google/adk-python/tree/main/.agents/skills) (`adk-agent-builder`, `adk-debug`) or [google/agents-cli](https://github.com/google/agents-cli) via [vendor-skills](../../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [ADK docs](https://adk.dev/)
- [Workflows](https://adk.dev/workflows/)
- [Python SDK](https://github.com/google/adk-python)
- [evaluation](../evaluation/GUIDE.md)
