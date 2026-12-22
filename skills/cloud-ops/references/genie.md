---
name: genie
description: "Run local Genie Code CLI (genie) workflows safely with profiles, sandboxes, and MCP secrets."
---

# Genie Code CLI

`genie` uses Databricks CLI (`>= 1.0.0`) `~/.databrickscfg` profiles, Unity Catalog, Partner-powered AI, and Unity Gateway (`GENIE_CODE_CLI` in `system.billing.usage`).

It loads repo `AGENTS.md`, `.agents/skills/`, `.genie/`, `~/.agents/skills/`, and `$GENIE_HOME/skills/` (default `~/.genie`, bundled skills in `.system/`).

## Workflow

### 1. Check environment and run safely

- Use read-only or workspace-write sandboxes.
- Isolate untrusted repos with `--ignore-user-config --ignore-rules`.

```bash
genie doctor --json
genie exec --json --ephemeral -s read-only -C <dir> "PROMPT"
genie review --uncommitted
```

## Gotchas

### Profiles, MCP secrets, and sandboxing

- **Profile flag**: `genie -p <name>` layers `$GENIE_HOME/<name>.config.toml` rather than `~/.databrickscfg`, so set `DATABRICKS_CONFIG_PROFILE` for Databricks profiles.
- **MCP secrets**: `--env KEY=VAL` writes literals to `config.toml`, so forward stdio secrets via `env_vars = ["ENV_VAR"]` or `with-secret` and HTTP secrets via `--bearer-token-env-var ENV_VAR`.
- **Sandboxing**: Never pass `-s danger-full-access`, `--dangerously-bypass-approvals-and-sandbox`, or `--dangerously-bypass-hook-trust` on untrusted repos (`genie review` omits `-s`).
- **Layout and compliance**: Keep the mise package intact so `bin/genie` resolves `genie-package.json`, and note `--search` is unavailable on compliance-security-profile workspaces.

## Documentation

- [Genie Code CLI](https://docs.databricks.com/aws/en/genie-code/genie-code-cli)
- [Genie Code CLI releases](https://github.com/databricks/genie-code-cli/releases)
- [databricks](databricks.md)
