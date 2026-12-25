---
name: agents-cli
description: "Guardrails for opt-in google-agents-cli scaffolds, telemetry, auth, and official skills."
---

# Agents CLI Guardrails

Opt-in enterprise scaffolding (Agent Runtime, Gateway, Terraform, BigQuery) while new agents default to [google-adk](google-adk.md).

`dot` exports `AGENTS_CLI_TELEMETRY=0` globally, and scripted runs must also pass `CI=1`.

## Install and Safety

- **Isolate the CLI**: Install pinned `google-agents-cli` via `uv tool install`, never inside app dependencies, and audit `cryptography` and `pyopenssl`.
- **Dry-run mutations**: Preview `scaffold upgrade`, `scaffold enhance`, and `deploy` with `--dry-run` before authorized runs.
- **Env var**: Keep `GOOGLE_GENAI_USE_ENTERPRISE=true` (never `GOOGLE_GENAI_USE_VERTEXAI`), and preserve generated layouts while unmasking blanket lint ignores.
- **Check import effects**: Generated `app/agent.py` can call BigQuery on import when a project is set, so inspect statically before running tests offline.

## Gotchas

- **Avoid `setup`**: Installs globally, so use [vendor-skills](../../agent-harnesses/references/vendor-skills.md) and project-scoped `extension add`.
- **Avoid `login`**: Overwrites ADC scopes, so authenticate with `dot login gcp` and follow [request-contracts](request-contracts.md).
- **Silent checks and backups**: Without `CI=1`, runs `npx -y skills`, while `scaffold enhance` probes metadata offline and copies `.env` into `~/.agents-cli/backups/` even on `--dry-run`.
- **Gateway egress and CI**: `--agent-gateway` sets root-CA trust only, and harden generated workflows to SHA-pinned actions per [threat-model](../../code-security/references/threat-model.md).

## Official Skills

- Vet and install project-scoped `google/agents-cli` skills per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) for current scaffold and deploy flags.

## Documentation

- [google/agents-cli](https://github.com/google/agents-cli)
- [google/agents-cli releases](https://github.com/google/agents-cli/releases)
- [ADK](https://adk.dev/)
- [evaluation](evaluation/GUIDE.md)
