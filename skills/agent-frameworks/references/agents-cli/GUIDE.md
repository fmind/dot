---
name: agents-cli
description: "Scaffold, test, eval, and deploy enterprise ADK agents with agents-cli."
---

# Agents CLI

Opt-in enterprise scaffolding (Agent Runtime, Gateway, Terraform, BigQuery) while new agents default to [google-adk](../google-adk.md) on [python/foundation bootstrap](../../../python/references/foundation/references/bootstrap.md).

`dot` exports `AGENTS_CLI_TELEMETRY=0` globally, and scripted runs also need `CI=1` per [scaffold qualification](references/scaffold-qualification.md).

## Workflow

### 1. Install isolated in `uv tool`

- Never add `google-agents-cli` to app dependencies.
- Pin `google-agents-cli==<version>` (skip prerelease alphas) and audit `cryptography` and `pyopenssl`.

```bash
uv tool install "google-agents-cli==<version>"
CI=1 agents-cli --version
uv pip list --python ~/.local/share/uv/tools/google-agents-cli/bin/python
```

### 2. Scaffold or upgrade

- Default to full ADK with `--skip-checks --yes`, adding `--prototype` only on request.
- Vet `google/agents-cli` skills project-scoped via [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md).
- Dry-run upgrades and target changes per [checklist](references/scaffold-qualification.md#checklist).

```bash
CI=1 agents-cli create <name> --agent adk_python \
  --agent-guidance-filename AGENTS.md --agent-gateway --bq-analytics \
  --deployment-target agent_runtime --cicd-runner github_actions --skip-checks --yes
agents-cli scaffold upgrade --dry-run
agents-cli scaffold enhance --dry-run
```

### 3. Implement and test offline first

- Preserve `agent.py`, `fast_api_app.py`, `agents-cli-manifest.yaml`, and generated tests with strict types and narrow permissions.
- Isolate env vars and credentials before smoke runs per [runtime checks](references/scaffold-qualification.md#check-runtime-and-import-effects).

```bash
CI=1 agents-cli install --locked
CI=1 agents-cli lint && uv run pytest -q tests/unit
# authorized smoke:
agents-cli run "<domain tool-smoke prompt>"
```

### 4. Evaluate and instrument

- `eval run` and `grade` exit `1` on `--qps` errors, `thresholds:` misses, or `--fail-under METRIC=SCORE`.
- Wire structlog and OTel ([observability](../../../python/references/observability.md)) without prompt, secret, or PII bodies.

```bash
agents-cli eval run --dataset <cases.json> --output <dir>
agents-cli eval compare <baseline.json> <candidate.json>
```

### 5. Preview and gate deploy

- Use `--no-agent-gateway` on `cloud_run` and `gke`, and review Terraform plus service-account defaults.
- Run `deploy --dry-run` before authorized deploys, then smoke-test live (A2A registers Agent Registry).

```bash
CI=1 agents-cli scaffold enhance --deployment-target <agent_runtime|cloud_run|gke> --skip-checks --yes --dry-run
agents-cli deploy --dry-run
# post-deploy smoke:
agents-cli run --url <url> --mode <a2a|adk> "<smoke prompt>"
```

## Gotchas

### CLI and scaffold

- **Avoid `setup`**: Installs globally, so use [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) and project-scoped `extension add`.
- **Avoid `login`**: Overwrites ADC scopes, so use `dot login gcp`.
- **Silent checks**: Without `CI=1`, runs `npx -y skills` and writes `~/.agents/.acli_skills_check` (12h PyPI check always runs).
- **Scaffold profile**: Apply [generated Python profile](references/scaffold-qualification.md#generated-python-profile) after scaffolding.

### Gateway and security

- **Root-CA only**: `--agent-gateway` adds root-CA trust only, while egress needs `deploy --agent-gateway-egress <gw>`.
- **Identity and secrets**: Use ADC, narrow SAs, verified GA models ([request-contracts](../request-contracts.md)), Secret Manager, and [threat-model](../../../code-security/references/threat-model.md).

## Documentation

- [ADK](https://adk.dev/)
- [google/agents-cli](https://github.com/google/agents-cli)
- [Agent Runtime](https://docs.cloud.google.com/gemini/platform/scale)
- [evaluation](../evaluation/GUIDE.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
