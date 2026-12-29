---
name: databricks
description: "Operate Databricks bundles, jobs, Unity Catalog, Genie spaces, and local genie Code CLI."
---

# Databricks & Genie Code CLI Guardrails

Prefer OAuth U2M or CI `github-oidc` WIF (`id-token: write`), and verify `databricks current-user me` first.

## Bundles, Jobs, and Unity Catalog (`databricks`)

- **Pin `--profile` and `--target`**: Keep `plan.json` gitignored, pass `--limit` on supported lists, and verify cluster autotermination.
- **Strict profile matching**: Set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles because `DATABRICKS_TOKEN` bypasses host matching (omit in CI without `~/.databrickscfg`).
- **Bundle engine**: `bundle.engine: terraform` errors and first deploy migrates state, so align local and CI CLI versions first.
- **Skill lookup safety**: Prefer `databricks skills list`, `search`, or `read` over `databricks aitools`, which defaults to `--scope global` (pass `--path <dir>` to preview).

## Local Genie Code CLI (`genie`)

Pin `github:databricks/genie-code-cli` per project. It reads repo `AGENTS.md`, `.agents/skills/`, `.genie/`, `~/.agents/skills/`, and `$GENIE_HOME/skills/`.

- **Sandbox by default**: Use read-only or workspace-write sandboxes (`genie exec --ephemeral -s read-only`), and pass `--ignore-user-config --ignore-rules` on untrusted repos.
- **Profile flag quirk**: `genie -p <name>` loads `$GENIE_HOME/<name>.config.toml` rather than `~/.databrickscfg`, so set `DATABRICKS_CONFIG_PROFILE` for Databricks profiles.
- **MCP secrets**: `--env KEY=VAL` writes literals to `config.toml`, so forward stdio secrets via `env_vars` or `dot secret` and HTTP secrets via `--bearer-token-env-var`.
- **No unsafe bypass flags**: Never pass `-s danger-full-access`, `--dangerously-bypass-approvals-and-sandbox`, or `--dangerously-bypass-hook-trust` on untrusted repos.
- **Packaging and compliance**: Keep the mise package layout intact for `genie-package.json`, and note `--search` is unavailable on compliance-security-profile workspaces.

## Official Skills

- Vet `databricks/databricks-agent-skills` (top-level `skills/`, not `plugins/databricks/`) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Documentation

- [Databricks CLI](https://docs.databricks.com/aws/en/dev-tools/cli)
- [DABs](https://docs.databricks.com/aws/en/dev-tools/bundles)
- [Genie Code CLI](https://docs.databricks.com/aws/en/genie-code/genie-code-cli)
