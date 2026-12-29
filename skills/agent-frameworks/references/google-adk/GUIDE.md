---
name: google-adk
description: "Build Google ADK agents, workflows, tools, sessions, and opt-in agents-cli scaffolds."
---

# Google ADK

Primary GCP agent framework beyond [google-genai](../google-genai.md), using ADC, explicit project, and `global` ([docs](https://adk.dev/), [workflows](https://adk.dev/workflows/)).

## Guardrails

- **Align versions**: Keep `google-adk` and `google-genai` aligned in lockfiles, and verify upstream skill claims against the locked SDK.
- **State prefixes**: Unprefixed is session-scoped, `user:` spans one user, `app:` spans all users (no secrets or PII), and `temp:` is invocation-local.
- **Graph workflows**: Prefer `Workflow` over deprecated `SequentialAgent`, `ParallelAgent`, and `LoopAgent`.
- `FunctionNode` defaults to `parameter_binding="state"`.
- **Offline tests and eval**: Test tools and two-user isolation offline with fakes, then run `adk eval --num_runs` per [evaluation](../evaluation.md).
- **OTel GenAI spans**: ADK defaults to newer OTel GenAI semconv, so check `ADK_TELEMETRY_SCHEMA_VERSION_OPT_IN` when migrating legacy dashboards.
- **Go SDK (`google.golang.org/adk/v2`)**: Layer [adk_go_main.go.template](templates/adk_go_main.go.template) onto [go/foundation](../../../go/references/foundation/GUIDE.md) and inspect APIs via `go doc`.

## Agents CLI (Opt-In)

Use `google-agents-cli` only for Agent Runtime, Gateway, Terraform, or BigQuery scaffolds.

`dot` exports `AGENTS_CLI_TELEMETRY=0` globally, and scripted runs must pass `CI=1`.

- **Isolate and dry-run**: Install pinned via `uv tool install` (never app deps), audit `cryptography` and `pyopenssl`, and preview upgrades or deploys with `--dry-run`.
- **Env and lint**: Keep `GOOGLE_GENAI_USE_ENTERPRISE=true` (never `GOOGLE_GENAI_USE_VERTEXAI`) and unmask generated lint ignores.
- **Inspect before testing**: Read generated `app/agent.py` statically before offline tests because it can call BigQuery on import.
- **Avoid `setup` and `login`**: `setup` installs globally (use [vendor-skills](../../../agent-harnesses/references/vendor-skills.md)), and `login` overwrites ADC scopes (use `dot login gcp`).
- **Hidden side effects**: Without `CI=1` it runs `npx -y skills`.
- **`--dry-run` backup leak**: `scaffold enhance` copies `.env` into `~/.agents-cli/backups/` even on `--dry-run`, so SHA-pin generated workflows per [threat-model](../../../code-security/references/threat-model.md).
- **Upstream skills**: Vet project-scoped [google/adk-python skills](https://github.com/google/adk-python/tree/main/.agents/skills) or [google/agents-cli](https://github.com/google/agents-cli) per [vendor-skills](../../../agent-harnesses/references/vendor-skills.md).
