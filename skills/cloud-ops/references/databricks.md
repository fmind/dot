---
name: databricks
description: "Operate Databricks bundles, jobs, pipelines, Unity Catalog, and Genie spaces."
---

# Databricks CLI Guardrails

Pin `databricks-cli` per project, prefer OAuth U2M or CI `github-oidc` WIF (`id-token: write`), and verify `databricks current-user me` first.

For local Genie Code CLI workflows, use [genie](genie.md).

## Auth and Scoping

- **Pin `--profile` and `--target`**: Always scope bundle and API calls, re-plan after edits (keep `plan.json` gitignored), pass `--limit` on supported lists, and verify cluster autotermination.
- **Strict profile matching**: Set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles because `DATABRICKS_TOKEN` bypasses host matching (omit in CI without `~/.databrickscfg`).
- **Gate mutations**: Require approval before `--target prod`, cluster restarts, ACL changes, or schema DDL, and never commit `DATABRICKS_TOKEN`.

## Gotchas

- **Bundle engine**: `bundle.engine: terraform` errors and first deploy migrates state, so align local and CI CLI versions first.
- **Skill lookup safety**: Prefer `databricks skills list`, `search`, or `read` over `databricks aitools`, which defaults to `--scope global` (pass `--path <dir>` to preview).

## Official Skills

- Vet `databricks/databricks-agent-skills` (top-level `skills/`, not `plugins/databricks/`) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Databricks CLI](https://docs.databricks.com/aws/en/dev-tools/cli)
- [DABs](https://docs.databricks.com/aws/en/dev-tools/bundles)
- [genie](genie.md)
