---
name: databricks
description: "Operate Databricks bundles, jobs, pipelines, Unity Catalog, genie."
---

# Databricks CLI

Operate DABs, compute, jobs, pipelines, Unity Catalog, and Genie spaces with `databricks`, plus local Data and AI workflows with `genie` (Genie Code CLI).

Pass `--profile <profile>` and `--target <target>` before mutations or billable runs, and set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles (requires `~/.databrickscfg`, so omit it in CI) because `DATABRICKS_TOKEN` bypasses host matching.

## Workflow

### 1. Check profile and caller

- Verify active profiles and caller identity first, preferring OAuth U2M (`databricks auth login --host <url> --profile <profile>`).

```bash
databricks auth profiles --skip-validate
databricks current-user me --profile <profile>
```

### 2. Validate, plan, and deploy bundles

- Re-plan after edits because `deploy --plan` checks remote drift only, and keep `plan.json` gitignored.

```bash
databricks bundle validate -t dev -p <profile>
databricks bundle plan -t dev -p <profile> -o json > plan.json
databricks bundle deploy -t dev -p <profile> --plan plan.json
databricks bundle run <job-or-pipeline-key> -t dev -p <profile>
```

### 3. Inspect Unity Catalog, compute, runs, and Genie

- Pass `--limit` on supported `list` commands like `jobs list-runs` (CLI `1.25+`) to avoid full scans, noting `genie list-spaces` does not accept `--limit`.

```bash
databricks catalogs|schemas|tables|clusters get <full-name-or-id> -p <profile> -o json
databricks jobs list-runs --job-id <job-id> --limit 10 -p <profile>
databricks genie list-spaces -p <profile> -o json
databricks genie ask "QUESTION" -p <profile> -o json
```

### 4. Gate mutations

- Require explicit approval before `--target prod`, cluster restarts, ACL changes, or schema DDL.
- See [genie](references/genie.md) for local `genie` CLI sandbox, profile, layout, compliance, and MCP-secret rules.

## Gotchas

### Bundles and compute

- **Direct bundle engine (CLI `1.20+`, `1.32+` notes)**: `bundle.engine: terraform` errors and first deploy migrates state, so pin `1.19.x` if needed and align local and CI versions. On DABs `v1.32+`, quote `*` resource keys and expect `bundle deployment unbind`/`bind` for detached resource ownership changes.
- **Read-only skill lookup**: Prefer `databricks skills list|search|read` over `databricks aitools` auto-installers.
- **Check cluster autotermination** before starting compute.

### Auth and extensions

- **Keyless CI first**: Use [workload identity federation](https://docs.databricks.com/aws/en/dev-tools/auth/provider-github) (`DATABRICKS_AUTH_TYPE: github-oidc`, `DATABRICKS_HOST`, `DATABRICKS_CLIENT_ID`, `id-token: write`), else OAuth M2M (`DATABRICKS_CLIENT_ID`, `DATABRICKS_CLIENT_SECRET`), and never commit `DATABRICKS_TOKEN`.
- **Ignore `databricks aitools` auto-install hints**: CLI `1.28+` defaults to `--scope global` across detected agents, so preview into a non-discovery `<dir>` via `databricks aitools install --path <dir> --skills <name>` per [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md).

## Official Skills

- Upstream: `databricks/databricks-agent-skills` (top-level `skills/`, not `plugins/databricks/`).

## Documentation

- [Databricks CLI](https://docs.databricks.com/aws/en/dev-tools/cli) ([releases](https://github.com/databricks/cli/releases))
- [DABs](https://docs.databricks.com/aws/en/dev-tools/bundles)
- [Genie Code CLI](https://docs.databricks.com/aws/en/genie-code/genie-code-cli) ([releases](https://github.com/databricks/genie-code-cli/releases))
- [Unity Catalog](https://docs.databricks.com/aws/en/data-governance/unity-catalog)
- Companion skills: [sql](../../../sql/SKILL.md), [python](../../../python/SKILL.md).
