---
name: agents-cli
description: "Scaffold, test, eval, and deploy enterprise ADK agents with agents-cli."
---

# Agents CLI

Strictly opt-in enterprise scaffolding (Agent Runtime, Gateway, Terraform, BigQuery analytics) via `agents-cli`. New agents default to [google-adk](../google-adk.md) on [python/foundation](../../../python/references/foundation/references/bootstrap.md). Budget for post-scaffold qualification ([scaffold qualification](references/scaffold-qualification.md)).

## Workflow

### 1. Install isolated in `uv tool`

- Never add `google-agents-cli` to app dependencies, and always pass `CI=1 AGENTS_CLI_TELEMETRY=0` on scripted runs.
- Pin the latest qualified release (`google-agents-cli==1.18.0`), which defaults projects and eval judges to `gemini-4-hydrogen`, isolates PR checks under `pr_checks_sa`, adds `scaffold enhance --from-adk-project` and `--memory-bank`, and patches `ty` lint compatibility.
- Audit resolved `cryptography` and `pyopenssl` pins (`uv tool run --from google-agents-cli==1.18.0 uv audit`) and add a paired `--overrides` file only if an upstream pin still holds a vulnerable release.

```bash
UV_MALWARE_CHECK=1 uv tool install --preview-features malware-check "google-agents-cli==1.18.0"
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli --version
```

### 2. Scaffold or upgrade

- Default to full ADK with `--skip-checks --yes` (rehearse flags per [scaffold qualification](references/scaffold-qualification.md)), and vet `google/agents-cli` skills project-scoped via [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (first-party extensions moved to `google/agents-cli-extensions`).
- Pass `--prototype` only on request (`--adk` also forces it).
- For existing projects, use `agents-cli scaffold upgrade --dry-run` for manifest-tracked upgrades or `agents-cli scaffold enhance --dry-run` to change targets or flags in place ([checklist](references/scaffold-qualification.md#checklist)).

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli create <name> --agent adk_python \
  --agent-guidance-filename AGENTS.md --agent-gateway --bq-analytics \
  --deployment-target agent_runtime --cicd-runner github_actions --skip-checks --yes
```

### 3. Implement and test offline first

- Preserve `agent.py`, `fast_api_app.py`, `agents-cli-manifest.yaml`, and generated tests per [google-adk](../google-adk.md), giving tools strict types, narrow permissions, and explicit errors.
- Unset `UV_PROJECT`, `VIRTUAL_ENV`, and `COVERAGE_FILE`, mock clients, and isolate credentials before authorized smoke runs, since importing `app.agent` with `GOOGLE_CLOUD_PROJECT` set can create a BigQuery dataset ([cloud effects](references/scaffold-qualification.md#checklist)).

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli install --locked
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli lint && uv run pytest -q tests/unit
# authorized tool/edge smoke:
agents-cli run "<domain tool-smoke prompt>"
```

### 4. Evaluate and instrument

- Run authorized evals and offline comparisons (`eval run` and `grade` exit `1` on errors with `--qps`, `thresholds:` misses, or `--fail-under METRIC=SCORE`, and print `RESULT: NOT GATED` when no thresholds are set in `1.16+`).
- Wire structlog plus OpenTelemetry ([observability](../../../python/references/observability.md)) without prompt, completion, secret, or PII bodies, passing `--otel-to-cloud` only when authorized.

```bash
# authorized eval run, then offline comparison:
agents-cli eval run --dataset <cases.json> --output <dir>
agents-cli eval compare <baseline.json> <candidate.json>
```

### 5. Preview and gate deploy

- Dry-run target changes (`--no-agent-gateway` on `cloud_run` or `gke`), inspect generated Terraform and identity defaults (`--agent-runtime-identity-default service_account` or `--cloud-run-identity-default service_account`), and run `agents-cli deploy --dry-run` (runs preflight checks, exits `1` on failure, prints Cloud Run Agent Identity IAM roles).
- Deploy only with approval (A2A registers Agent Registry), then verify live.

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli scaffold enhance --deployment-target <agent_runtime|cloud_run|gke> --skip-checks --yes --dry-run
agents-cli deploy --dry-run
# post-deploy smoke after approval:
agents-cli run --url <url> --mode <a2a|adk> "<smoke prompt>"
```

## Gotchas

- **Never run `agents-cli setup` or `agents-cli login`**: `setup` installs globally, so follow [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (`extension add` without `--global` stays project-scoped). `login` overwrites ADC scopes, so use `dot login gcp`.
- **Silent network and `$HOME` writes**: Without `CI=1`, `agents-cli` invokes `npx -y skills@1.5.9` and writes `~/.agents/.acli_skills_check` even when `AGENTS_CLI_TELEMETRY=0`. The 12h PyPI version check runs regardless.
- **Keep scaffold quality**: Apply [generated Python profile](references/scaffold-qualification.md#generated-python-profile) immediately, and omit `--session-type` on built-in `agent_runtime` templates unless an extension opts in ([checklist](references/scaffold-qualification.md#checklist)).
- **Gateway and security**: `--agent-gateway` adds root-CA trust only (egress needs `deploy --agent-gateway-egress <gw>` with approval). Use ADC, narrow SAs, verified GA models ([request-contracts](../request-contracts.md)), Secret Manager, and [threat-model](../../../code-security/references/threat-model.md).

## Documentation

- [ADK](https://adk.dev/)
- [google/agents-cli](https://github.com/google/agents-cli) ([releases](https://github.com/google/agents-cli/releases))
- [Agent Runtime](https://docs.cloud.google.com/gemini/platform/scale)
- Companion skills: [python/foundation](../../../python/references/foundation/GUIDE.md), [observability](../../../python/references/observability.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), [google-developer](../../../gcloud/references/google-developer.md), [evaluation](../evaluation/GUIDE.md).
