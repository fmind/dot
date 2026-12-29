---
name: cloud-data
description: "Operate AWS, Azure, Cloudflare (npm:cf), and Databricks (+genie) CLIs with identity, scoping, and secret guardrails."
---

# Cloud & Data CLIs

Follow shared install, scoping, and mutation rules in [cloud-ops](../SKILL.md).

## AWS

- **Auth and identity**: Use `aws sso login` or `aws login --remote` instead of static keys, verify `aws sts get-caller-identity`, and pass `--profile` and `--region`.
- **Bounded JSON reads**: Pair `--query` with `--max-items`, keep `NextToken`, pass `--no-cli-pager --cli-error-format json`, and report `AccessDeniedException` directly.
- **Disable toolkit hints**: Set `AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED=true` (`fmind/dot` exports it), and never run `aws configure agent-toolkit --yes`.
- **Vendor skills**: Inspect `aws agent-toolkit list-available-skills` and vet snapshots per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

## Azure

- **Auth and identity**: Use MFA (`--use-device-code` headless) or CI OIDC WIF, verify `az account show`, and pass `--subscription <id>` on every call.
- **Bounded reads**: Pair `--query` with Azure Resource Graph `limit` or server filters, and flag capped inventory results as partial.
- **Telemetry**: `fmind/dot` exports `AZURE_CORE_COLLECT_TELEMETRY=false`. Pass `--only-show-errors` on commands.
- **Credential bans**: Never run `az account get-access-token`, `az keyvault secret show`, `az storage account keys list`, or `az acr credential show`.

## Cloudflare

- **Package collision**: Always install `npm:cf` via `mise use --pin npm:cf` because bare `cf` installs Cloud Foundry.
- **Telemetry and scoping**: Export `CF_SEND_TELEMETRY=0` (`cf cli telemetry disable` if unconfigured).
- Pass `--profile <name>`, `-z <zone>`, and `-q` (`CF_QUIET=1`) on every Cloudflare call.
- **Offline schemas**: Run `cf -q docs search`, `cf -q cli search`, and `cf -q schema <svc> <res> <act>` before mutating, using `--dry-run` or `--local`.
- **Secret handling**: Avoid `--text` and dotenv parsing (expands `$VAR`). Pass a `0600` temp JSON file to `--secrets @<tmpfile>` or use `dot secret`.
- **Piped stdin trap**: Never pipe stdin into `cf deploy` because it skips prompts.
- Require approval before DNS, deploys, purges, WAF, Zero Trust, storage writes, billing calls, or `--force`.

## Databricks

- **Auth and scoping**: Prefer OAuth U2M or CI `github-oidc` WIF (`id-token: write`).
- Verify `databricks current-user me` first, pass `--profile` and `--target`, and gitignore `plan.json`.
- **Limits and cost**: Pass `--limit` on supported lists and verify cluster autotermination.
- **Strict profile match**: Set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles (`DATABRICKS_TOKEN` bypasses host matching).
- Omit strict profile matching in CI without `~/.databrickscfg`.
- **Bundle engine**: `bundle.engine: terraform` errors and first deploy migrates state, so align local and CI CLI versions first.
- **Skill lookup safety**: Prefer `databricks skills list`, `search`, or `read` over `databricks aitools`, which defaults to `--scope global` (`--path <dir>` previews).
- **Vendor skills**: Vet `databricks/databricks-agent-skills` top-level `skills/` rather than `plugins/databricks/` per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).

### Genie Code CLI

Pin `github:databricks/genie-code-cli` per project. It reads `AGENTS.md`, `.agents/skills/`, `.genie/`, `~/.agents/skills/`, and `$GENIE_HOME/skills/`.

- **Sandbox default**: Run `genie exec --ephemeral -s read-only`, and pass `--ignore-user-config --ignore-rules` on untrusted repos.
- **Profile flag quirk**: `genie -p <name>` loads `$GENIE_HOME/<name>.config.toml`, not `~/.databrickscfg`, so set `DATABRICKS_CONFIG_PROFILE` instead.
- **MCP secrets**: `--env KEY=VAL` writes literals to `config.toml`.
- Forward stdio secrets via `env_vars` or `dot secret`, and HTTP secrets via `--bearer-token-env-var`.
- **Blocked bypass flags**: Never pass `-s danger-full-access`, `--dangerously-bypass-approvals-and-sandbox`, or `--dangerously-bypass-hook-trust` on untrusted repos.
- **Layout and compliance**: Keep the mise package layout intact for `genie-package.json`, and note `--search` is unavailable on compliance-security-profile workspaces.
