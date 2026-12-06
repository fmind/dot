---
name: agents-cli
description: "Scaffold, test, eval, and deploy enterprise ADK agents with agents-cli."
---

# Agents CLI

Strictly opt-in enterprise scaffolding (Agent Runtime, Gateway, Terraform, BigQuery analytics) via `agents-cli`. New agents default to [google-adk](../google-adk.md) on [python/foundation](../../../python/references/foundation/references/bootstrap.md). Budget for post-scaffold hardening (`1.16.0` scaffolds emit `<3.14`, ~882 MiB venvs, and fail `agents-cli lint` out of the box).

## Workflow

1. **Install isolated with paired CVE override**: `google-agents-cli==1.16.0` caps `pyopenssl<26.2` (holding `cryptography==47.0.0` with 4 active CVEs, while `[lint]` caps `ruff<0.16`). Overriding `cryptography>=50.0.0` alone crashes `import OpenSSL`. Keep `google-agents-cli` strictly inside `uv tool` (never in app deps) and pair `pyopenssl>=26.4.0` + `cryptography>=50.0.0` (accepting the `urllib3#5107` mTLS trade-off). Set `CI=1 AGENTS_CLI_TELEMETRY=0` on scripted runs to block silent `npx` skill checks:
   ```bash
   uv tool install --override <(printf 'pyopenssl>=26.4.0\ncryptography>=50.0.0\n') "google-agents-cli==1.16.0" && CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli --version
   ```
1. **Scaffold or upgrade**: default to full ADK with `--skip-checks --yes` (rehearse flags per [scaffold qualification](references/scaffold-qualification.md)). Vet `google/agents-cli` skills project-scoped via [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (first-party extensions moved to `google/agents-cli-extensions`):
   ```bash
   CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli create <name> --agent adk_python \
     --agent-guidance-filename AGENTS.md --agent-gateway --bq-analytics \
     --deployment-target agent_runtime --cicd-runner github_actions --skip-checks --yes
   ```
   Pass `--prototype` only on request (`--adk` also forces it). For existing projects, use `agents-cli scaffold upgrade --dry-run` for manifest-tracked version upgrades, or `agents-cli scaffold enhance --dry-run` to add or change targets/flags in place ([checklist](references/scaffold-qualification.md#checklist)).
1. **Implement with [google-adk](../google-adk.md)**: preserve `agent.py`, `fast_api_app.py`, `agents-cli-manifest.yaml`, and generated tests. Give tools strict types, narrow permissions, and explicit errors.
1. **Test offline first**: importing `app.agent` with `GOOGLE_CLOUD_PROJECT` set can create a BigQuery dataset ([cloud effects](references/scaffold-qualification.md#checklist)). Unset `UV_PROJECT`/`VIRTUAL_ENV`/`COVERAGE_FILE`, mock clients, and isolate credentials before authorized smoke runs:
   ```bash
   CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli install --locked && CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli lint && uv run pytest -q tests/unit
   agents-cli run "<domain tool-smoke prompt>"   # authorized tool/edge smoke
   ```
1. **Evaluate**: run `agents-cli eval run --dataset <cases.json> --output <dir>` (authorized), then `agents-cli eval compare <baseline.json> <candidate.json>` offline. `eval run`/`grade` exit 1 on errors (`--qps`), `thresholds:` misses, or `--fail-under METRIC=SCORE`, and print `RESULT: NOT GATED` when no thresholds are configured (`1.16+`).
1. **Instrument**: wire structlog + OTel ([observability](../../../python/references/observability.md)) without prompt/completion/secret/PII bodies. Pass `--otel-to-cloud` only when authorized.
1. **Preview and gate deploy**:
   - Dry-run target/identity changes with `CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli scaffold enhance --deployment-target <agent_runtime|cloud_run|gke> --skip-checks --yes --dry-run` (`--no-agent-gateway` on `cloud_run`/`gke`), inspecting Terraform and `--agent-runtime-identity-default service_account` / `--cloud-run-identity-default service_account`.
   - Run `agents-cli deploy --dry-run` (executes preflight checks, exits 1 on failure, and prints Cloud Run Agent Identity IAM roles).
   - Deploy only with approval (A2A registers Agent Registry), then verify via `agents-cli run --url <url> --mode <a2a|adk> "<smoke prompt>"`.

## Gotchas

- **Never run `agents-cli setup` or `agents-cli login`**: `setup` installs globally, so follow [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md) (`extension add` without `--global` stays project-scoped). `login` overwrites ADC scopes, so use `dot login gcp` instead.
- **Silent network and `$HOME` writes**: without `CI=1`, `agents-cli` invokes `npx -y skills@1.5.9` and writes `~/.agents/.acli_skills_check` even when `AGENTS_CLI_TELEMETRY=0`. The 12h PyPI version check runs regardless.
- **Keep scaffold quality**: apply [generated Python profile](references/scaffold-qualification.md#generated-python-profile) immediately. Omit `--session-type` on built-in `agent_runtime` templates unless an extension opts in ([checklist](references/scaffold-qualification.md#checklist)).
- **Gateway & security**: `--agent-gateway` adds root-CA trust only (egress needs `deploy --agent-gateway-egress <gw>` with approval). Use ADC + narrow SA, verified GA models ([request-contracts](../request-contracts.md)), Secret Manager, and [threat-model](../../../code-security/references/threat-model.md).

## Documentation

- [ADK](https://adk.dev/) · [google/agents-cli](https://github.com/google/agents-cli) ([releases](https://github.com/google/agents-cli/releases)) · [Agent Runtime](https://docs.cloud.google.com/gemini-enterprise-agent-platform/scale)
- Companions: [python/foundation](../../../python/references/foundation/GUIDE.md), [observability](../../../python/references/observability.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), [google-developer](../../../gcloud/references/google-developer.md), [evaluation](../evaluation/GUIDE.md).
