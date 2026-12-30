---
name: cloud-data
description: "Operate AWS, Azure, Cloudflare (npm:cf), and Databricks CLIs with identity, scoping, and secret guardrails."
---

# Cloud & Data CLIs

Follow shared install, scoping, and mutation rules in [cloud-ops](../SKILL.md).

## AWS

- **Auth and identity**: Use `aws sso login` or `aws login --remote` instead of static keys, verify `aws sts get-caller-identity`, and pass `--profile` and `--region`.
- **Bounded JSON reads**: Pair `--query` with `--max-items`, keep `NextToken`, pass `--no-cli-pager --cli-error-format json`, and report `AccessDeniedException` directly.
- **Disable toolkit hints**: Set `AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED=true` on unconfigured hosts, and never run `aws configure agent-toolkit --yes`.

## Azure

- **Auth and identity**: Use MFA (`--use-device-code` headless) or CI OIDC WIF, verify `az account show`, and pass `--subscription <id>` on every call.
- **Bounded reads**: Pair `--query` with Azure Resource Graph `limit` or server filters, and flag capped inventory results as partial.
- **Telemetry**: Set `AZURE_CORE_COLLECT_TELEMETRY=false` and pass `--only-show-errors`.
- **Credential bans**: Never run `get-access-token`, `keyvault secret show`, `storage account keys list`, or `acr credential show`.

## Cloudflare

- **Package collision**: Always install `npm:cf` via `mise use --pin npm:cf` because bare `cf` installs Cloud Foundry.
- **Telemetry and scoping**: Export `CF_SEND_TELEMETRY=0`, pass `--profile <name>`, `-z <zone>`, and `-q` (`CF_QUIET=1`), and inspect `cf -q schema` before mutating.
- **Secret flags**: Pass a `0600` temp JSON file to `--secrets @<tmpfile>` instead of `--text` or dotenv.
- **Stdin trap**: Never pipe stdin into `cf deploy` because it skips prompts.

## Databricks

- **Auth**: Prefer OAuth U2M or CI `github-oidc` WIF (`id-token: write`) and verify `databricks current-user me`.
- **Scoping**: Pass `--profile` and `--target`, and gitignore `plan.json`.
- **Strict profile match**: Set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles, omitting it in CI without `~/.databrickscfg`.
- **Versions and pagination**: Align local/CI CLI versions and pass `--limit` on lists.
- **Vendor skills**: Inspect via `databricks skills list/search/read` and vet snapshots per [vendor-skills](../../agent-harnesses/references/vendor-skills.md).
