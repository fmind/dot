# Full scaffold qualification

## Rehearse flag changes

Run `agents-cli --version && agents-cli create --help && cd "$(mktemp -d)"`, then invoke [GUIDE.md](../GUIDE.md#workflow)'s `agents-cli create` as `verified-agent` with `GOOGLE_CLOUD_PROJECT=example-agent-project` (`--skip-checks` skips cloud checks, not `.env` resolution from env/gcloud). Never source `.env` or run code against the fixture project.

## Checklist

1. **Inspect generated artifacts** (do not trust the banner):
   - **ADK & Agent Runtime**: `app/agent.py`, `AGENTS.md`, `agents-cli-manifest.yaml` (`deployment_target: agent_runtime`), `app/app_utils/services.py` session factory.
   - **Gateway & BigQuery**: `agent_gateway: true` + Dockerfile `AGENT_GATEWAY_ROOT_CERTIFICATES`, and `BigQueryAgentAnalyticsPlugin` in `app/agent.py` (manifest may omit this flag).
   - **CI & Terraform**: `.github/workflows/{pr_checks,staging,deploy-to-prod}.yaml`, `deployment/terraform/` (CI IAM + services).
1. **Check session selection**: `--session-type` does not apply to `agent_runtime` (warns and records `session_type: none`). `services.py` selects `VertexAiSessionService` under injected runtime identity, in-memory locally, or `SESSION_SERVICE_URI`.
1. **Install and lint**:
   - Unset `UV_PROJECT`, `VIRTUAL_ENV`, and `COVERAGE_FILE`, run `CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli install --locked && agents-cli lint`, record the Terraform pin, and apply [generated Python profile](#generated-python-profile).
   - On `1.18.0+`, `ty` rule keys are patched (legacy `1.16.0` scaffolds emitted `requires-python = ">=3.11,<3.14"`, ~882 MiB venvs on Python 3.13, and failed `agents-cli lint` out of the box on renamed `ty` keys `unresolved-import` / `unresolved-attribute`). Verify generated `requires-python` and `ty` lint output on each release.
1. **Check import side effects**: `app/agent.py` calls `bigquery.Client` and `create_dataset(..., exists_ok=True)` at import when a project is set. Verify offline via static inspection and mocks.
1. **Enhance in place carefully**:
   - Run `CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli scaffold enhance` from a clean Git tree with override flags + `--skip-checks --yes --dry-run` (it mutates `cwd`, and its positional arg is a template name rather than a path).
   - Expect exit 2 without overrides or `agents-cli-manifest.yaml`; `--skip-checks` still probes `169.254.169.254` for ~18 s when offline.
   - Real runs write `.agents-cli-original/` (blocking reruns until removed), and standard fallback copies the project (`.env` included) to `~/.agents-cli/backups/` even on `--dry-run` (delete rehearsal backups).
   - Re-pass analytics/gateway flags absent from the manifest, inspect diffs, and never pass `--force` or `--prefer-new`.

Verify provider calls, managed sessions, gateway egress, BigQuery delivery, IAM, CI, and deployment separately with authorization.

## Generated Python profile

Apply [python/foundation](../../../../python/references/foundation/GUIDE.md) checks without altering the generated layout:

1. **Check pins**: verify generator version, `requires-python` (generated `<3.14`), ADK pin, and lockfile together.
1. **Unmask lint and dummy tests**:
   - Drop file-wide `# ruff: noqa` and blanket `[tool.ty.rules]` ignores (older `1.16.0` scaffolds shipped invalid `ty` keys), align `[tool.ty.environment] python-version` (generated `3.10`) to `requires-python`, and fix root causes.
   - Replace placeholder `assert 1 == 1` tests with offline behavior tests and wire commands via [mise](../../../../mise/SKILL.md).
1. **Audit prereleases and env vars**: inspect alpha/beta lockfile packages (e.g., `opentelemetry-resourcedetector-gcp<=1.12.0a0`, though `1.14.0` is stable) and warnings. Keep `GOOGLE_GENAI_USE_ENTERPRISE=true` (fixed in Python templates in `1.16.0`), never `GOOGLE_GENAI_USE_VERTEXAI`.
1. **Harden GitHub Actions**: replace mutable tags (`@v4`/`@v2`) and `secrets: inherit` with 40-hex SHAs + version comments, `persist-credentials: false`, named secrets, and [jactionlint](../../../../github/SKILL.md) compliance.

Sources: [Google agents-cli](https://github.com/google/agents-cli) and [releases](https://github.com/google/agents-cli/releases).
