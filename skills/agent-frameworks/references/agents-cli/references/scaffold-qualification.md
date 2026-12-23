# Full scaffold qualification

Qualify `google-agents-cli==<version>` template output in an isolated temp directory before trusting a scaffold.

## Rehearse flag changes

- Invoke [GUIDE.md](../GUIDE.md#workflow)'s `agents-cli create` command as `verified-agent` with `GOOGLE_CLOUD_PROJECT=example-agent-project`.
- Remember `--skip-checks` skips cloud checks, not `.env` resolution from env or gcloud.
- Never source `.env` or run code against the fixture project.

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli --version && CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli create --help && cd "$(mktemp -d)"
```

## Checklist

### Inspect generated artifacts

- **ADK and Agent Runtime**: Verify `app/agent.py`, `AGENTS.md`, `agents-cli-manifest.yaml` (`deployment_target: agent_runtime`), and the `app/app_utils/services.py` session factory rather than trusting the banner.
- **Gateway and BigQuery**: Confirm `agent_gateway: true` plus Dockerfile `AGENT_GATEWAY_ROOT_CERTIFICATES`, and confirm `BigQueryAgentAnalyticsPlugin` in `app/agent.py` (the manifest may omit this flag).
- **CI and Terraform**: Review `.github/workflows/{pr_checks,staging,deploy-to-prod}.yaml` and `deployment/terraform/` for CI IAM and enabled services.

### Check runtime and import effects

- **Session selection**: `--session-type` does not apply to `agent_runtime` (warns and records `session_type: none`), while `services.py` selects `VertexAiSessionService` under injected runtime identity, in-memory locally, or `SESSION_SERVICE_URI`.
- **Import side effects**: `app/agent.py` calls `bigquery.Client` and `create_dataset(..., exists_ok=True)` at import when a project is set, so verify offline via static inspection and mocks.
- **Install and lint**: Unset `UV_PROJECT`, `VIRTUAL_ENV`, and `COVERAGE_FILE`, record the Terraform pin, and verify `ty` lint output against the scaffold.

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli install --locked && agents-cli lint
```

### Enhance in place carefully

- **Run from a clean tree**: Invoke `scaffold enhance` with override flags plus `--skip-checks --yes --dry-run` (it mutates `cwd`, and its positional arg is a template name, not a path).
- **Expect exit 2 and offline probe**: Missing overrides or `agents-cli-manifest.yaml` exits `2`, and `--skip-checks` still probes `169.254.169.254` for ~18 s when offline.
- **Clean up backups**: Real runs write `.agents-cli-original/` (blocking reruns until removed), and standard fallback copies the project (`.env` included) to `~/.agents-cli/backups/` even on `--dry-run`.
- **Preserve flags**: Re-pass analytics and gateway flags absent from the manifest, inspect diffs, and never pass `--force` or `--prefer-new`.

```bash
CI=1 AGENTS_CLI_TELEMETRY=0 agents-cli scaffold enhance \
  --deployment-target agent_runtime --skip-checks --yes --dry-run
```

Verify provider calls, managed sessions, gateway egress, BigQuery delivery, IAM, CI, and deployment separately with authorization.

## Generated Python profile

Apply [python/foundation](../../../../python/references/foundation/GUIDE.md) checks without altering the generated layout.

### Pins and lint

- **Check pins together**: Verify generator version, generated `requires-python`, ADK pin, and lockfile on each `agents-cli` release instead of assuming a fixed ceiling.
- **Unmask lint and align `ty`**: Drop file-wide `# ruff: noqa` and blanket `[tool.ty.rules]` ignores, align `[tool.ty.environment] python-version` to generated `requires-python`, and fix root causes.
- **Replace dummy tests**: Swap placeholder `assert 1 == 1` tests for offline behavior tests and wire commands via [mise](../../../../mise/SKILL.md).

### Lockfile, env vars, and CI

- **Audit prereleases**: Inspect alpha or beta lockfile packages and warnings before shipping.
- **Use current Vertex env var**: Keep `GOOGLE_GENAI_USE_ENTERPRISE=true`, never `GOOGLE_GENAI_USE_VERTEXAI`.
- **Harden GitHub Actions**: Replace mutable tags (`@v4`, `@v2`) and `secrets: inherit` with 40-hex SHAs plus version comments, `persist-credentials: false`, named secrets, and [arbitre](../../../../github/references/arbitre.md) compliance.

## Documentation

- [Google agents-cli](https://github.com/google/agents-cli)
- [Google agents-cli releases](https://github.com/google/agents-cli/releases)
