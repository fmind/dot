---
name: genie
description: "Run local Genie Code CLI (genie) workflows safely with profiles, sandboxes, and MCP secrets."
---

# Genie Code CLI Guardrails

Pin `github:databricks/genie-code-cli` per project. It reads repo `AGENTS.md`, `.agents/skills/`, `.genie/`, `~/.agents/skills/`, and `$GENIE_HOME/skills/`.

## Auth and Scoping

- **Sandbox by default**: Use read-only or workspace-write sandboxes (`genie exec --ephemeral -s read-only`), and pass `--ignore-user-config --ignore-rules` on untrusted repos.
- **Profile flag quirk**: `genie -p <name>` loads `$GENIE_HOME/<name>.config.toml` rather than `~/.databrickscfg`, so set `DATABRICKS_CONFIG_PROFILE` for Databricks profiles.

## Gotchas

- **MCP secrets**: `--env KEY=VAL` writes literals to `config.toml`, so forward stdio secrets via `env_vars` or `dot secret` and HTTP secrets via `--bearer-token-env-var`.
- **No unsafe bypass flags**: Never pass `-s danger-full-access`, `--dangerously-bypass-approvals-and-sandbox`, or `--dangerously-bypass-hook-trust` on untrusted repos.
- **Packaging and compliance**: Keep the mise package layout intact for `genie-package.json`, and note `--search` is unavailable on compliance-security-profile workspaces.

## Documentation

- [Genie Code CLI](https://docs.databricks.com/aws/en/genie-code/genie-code-cli)
- [databricks](databricks.md)
