---
name: agents-cli
description: "Scaffold, test, eval, and deploy enterprise ADK agents with agents-cli."
---

# Agents CLI

Opt-in enterprise scaffolding (Agent Runtime, Gateway, Terraform, BigQuery) while new agents default to [google-adk](../google-adk.md) on [python/foundation bootstrap](../../../python/references/foundation/references/bootstrap.md).

See [scaffold qualification](references/scaffold-qualification.md) for post-scaffold checks.

## Workflow

### 1. Install isolated in `uv tool`

- Never add `google-agents-cli` to app deps, and set `CI=1 AGENTS_CLI_TELEMETRY=0` on scripted runs.
- Pin `google-agents-cli==<version>` (skip prerelease alphas) and audit `cryptography`/`pyopenssl`.

```bash
uv tool install "google-agents-cli==<version>"
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli --version
# inspect tool deps or audit via PEP 723:
uv pip list --python ~/.local/share/uv/tools/google-agents-cli/bin/python
uv audit --script <tmp.py>
```

### 2. Scaffold or upgrade

- Default to full ADK with `--skip-checks --yes`, using `--prototype` only on request (`--adk` forces it).
- Vet `google/agents-cli` skills project-scoped via [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (extensions moved to `google/agents-cli-extensions`).
- Dry-run upgrades and target changes per [checklist](references/scaffold-qualification.md#checklist).

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli create <name> --agent adk_python \
  --agent-guidance-filename AGENTS.md --agent-gateway --bq-analytics \
  --deployment-target agent_runtime --cicd-runner github_actions --skip-checks --yes
# upgrade (manifest-tracked) or enhance:
agents-cli scaffold upgrade --dry-run
agents-cli scaffold enhance --dry-run
```

### 3. Implement and test offline first

- Preserve `agent.py`, `fast_api_app.py`, `agents-cli-manifest.yaml`, and generated tests with strict types, narrow permissions, and explicit errors.
- Unset `UV_PROJECT`, `VIRTUAL_ENV`, and `COVERAGE_FILE` and isolate creds before smoke runs, since importing `app.agent` with `GOOGLE_CLOUD_PROJECT` can create a BQ dataset.

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli install --locked
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli lint && uv run pytest -q tests/unit
# authorized smoke:
agents-cli run "<domain tool-smoke prompt>"
```

### 4. Evaluate and instrument

- `eval run` and `grade` exit `1` on `--qps` errors, `thresholds:` misses, or `--fail-under METRIC=SCORE` (`RESULT: NOT GATED` without thresholds).
- Wire structlog and OTel ([observability](../../../python/references/observability.md)) without prompt, completion, secret, or PII bodies (`--otel-to-cloud` only when authorized).

```bash
agents-cli eval run --dataset <cases.json> --output <dir>
agents-cli eval compare <baseline.json> <candidate.json>
```

### 5. Preview and gate deploy

- Use `--no-agent-gateway` on `cloud_run`/`gke`, review Terraform plus `--agent-runtime-identity-default`/`--cloud-run-identity-default service_account`, and run `deploy --dry-run` (exits `1` on failure, prints IAM roles).
- Deploy only with approval (A2A registers Agent Registry), then smoke-test live.

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli scaffold enhance --deployment-target <agent_runtime|cloud_run|gke> --skip-checks --yes --dry-run
agents-cli deploy --dry-run
# post-deploy smoke:
agents-cli run --url <url> --mode <a2a|adk> "<smoke prompt>"
```

## Gotchas

### CLI and scaffold

- **Avoid `setup`**: Installs globally, so use [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (`extension add` without `--global` stays project-scoped).
- **Avoid `login`**: Overwrites ADC scopes, so use `dot login gcp`.
- **Silent checks**: Without `CI=1`, runs `npx -y skills` and writes `~/.agents/.acli_skills_check` even with `AGENTS_CLI_TELEMETRY=0` (12h PyPI check always runs).
- **Scaffold checks**: Apply [generated Python profile](references/scaffold-qualification.md#generated-python-profile) and omit `--session-type` on built-in `agent_runtime` templates.

### Gateway and security

- **Root-CA only**: `--agent-gateway` adds root-CA trust only, while egress needs `deploy --agent-gateway-egress <gw>`.
- **Identity and secrets**: Use ADC, narrow SAs, verified GA models ([request-contracts](../request-contracts.md)), Secret Manager, and [threat-model](../../../code-security/references/threat-model.md).

## Documentation

- [ADK](https://adk.dev/)
- [google/agents-cli](https://github.com/google/agents-cli)
- [Releases](https://github.com/google/agents-cli/releases)
- [Agent Runtime](https://docs.cloud.google.com/gemini/platform/scale)
- [python/foundation](../../../python/references/foundation/GUIDE.md)
- [observability](../../../python/references/observability.md)
- [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md)
- [google-developer](../../../gcloud/references/google-developer.md)
- [evaluation](../evaluation/GUIDE.md)
