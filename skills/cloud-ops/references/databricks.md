---
name: databricks
description: "Operate Databricks bundles, jobs, pipelines, Unity Catalog, and Genie spaces."
---

# Databricks CLI

Operate DABs, compute, jobs, pipelines, Unity Catalog, and Genie spaces with `databricks`.

For local Genie Code CLI workflows, use [genie](genie.md).

Pass `--profile <profile>` and `--target <target>` before mutations or billable runs.

Set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles (omit in CI without `~/.databrickscfg`) because `DATABRICKS_TOKEN` bypasses host matching.

## Workflow

### 1. Check profile and caller

- Verify active profiles and caller identity first, preferring OAuth U2M.

```bash
# interactive OAuth U2M login:
databricks auth login --host <url> --profile <profile>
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

- Pass `--limit` on supported `list` commands like `jobs list-runs` to avoid full scans, noting `genie list-spaces` lacks `--limit`.

```bash
databricks catalogs get <full-name-or-id> -p <profile> -o json  # or schemas, tables, clusters
databricks jobs list-runs --job-id <job-id> --limit 10 -p <profile>
databricks genie list-spaces -p <profile> -o json
databricks genie ask "QUESTION" -p <profile> -o json
```

### 4. Gate mutations

- Require explicit approval before `--target prod`, cluster restarts, ACL changes, or schema DDL.

## Gotchas

### Bundles and compute

- **Direct bundle engine**: `bundle.engine: terraform` errors and first deploy migrates state, so align local and CI CLI versions before deploying.
- **Bundle resource keys**: Quote `*` resource keys and expect `bundle deployment unbind` or `bind` for detached ownership changes.
- **Read-only skill lookup**: Prefer `databricks skills list`, `search`, or `read` over `databricks aitools` auto-installers.
- **Check cluster autotermination**: Verify autotermination settings before starting compute.

### Auth and extensions

- **Keyless CI first**: Use [workload identity federation](https://docs.databricks.com/aws/en/dev-tools/auth/provider-github) with `DATABRICKS_AUTH_TYPE: github-oidc` and `id-token: write`, else OAuth M2M.
- **No committed tokens**: Never commit `DATABRICKS_TOKEN`.
- **Preview `databricks aitools` safely**: `aitools` defaults to `--scope global`, so preview into a non-discovery `<dir>` per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).
- **Read-only skill lookup**: Prefer `databricks skills list`, `search`, or `read` over `databricks aitools` auto-installers.

```bash
databricks aitools install --path <dir> --skills <name>
```

## Documentation

- [Databricks CLI](https://docs.databricks.com/aws/en/dev-tools/cli)
- [Databricks CLI releases](https://github.com/databricks/cli/releases)
- [DABs](https://docs.databricks.com/aws/en/dev-tools/bundles)
- [Unity Catalog](https://docs.databricks.com/aws/en/data-governance/unity-catalog)
- Upstream skills: `databricks/databricks-agent-skills` (top-level `skills/`, not `plugins/databricks/`)
- [genie](genie.md)
- [sql](../../sql/SKILL.md)
- [python](../../python/SKILL.md)
