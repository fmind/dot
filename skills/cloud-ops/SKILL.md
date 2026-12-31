---
name: cloud-ops
description: "Non-GCP cloud, data, and email CLIs: aws, az, cf (Cloudflare), databricks, resend."
---

# Cloud, Data & Email CLIs

Operate non-GCP cloud, data, and **Resend** email CLIs safely with explicit account, profile, and region pins.

Use [gcloud](../gcloud/SKILL.md) for GCP, [gws](../gws/SKILL.md) for Google Workspace, and [github](../github/SKILL.md) for GitHub.

## Shared guardrails

- **Project-pinned installs**: Add cloud CLIs to project `mise.toml` and run `mise lock && mise install` (`resend` is global, and `mise registry` shows backend prefixes), placing host-local installs in `~/.config/mise/config.local.toml` per [workstation isolation](../workstation/references/isolation.md).
- **Identity, bounds, and gates**: Verify caller identity first, pass explicit profile/project/region flags on every call, keep reads bounded as JSON without dumping tokens, and require explicit approval before IAM/RBAC edits, deploys, network rules, storage writes, email/broadcast sends, billing calls, or deletes.

## AWS

- **Auth and bounds**: Use `aws sso login` or `aws login --remote` instead of static keys, verify `aws sts get-caller-identity`, pass `--profile`, `--region`, `--query`, `--max-items` (keeping `NextToken`), `--no-cli-pager --cli-error-format json`, and report `AccessDeniedException` directly.
- **Toolkit trap**: Set `AWS_CLI_AGENT_TOOLKIT_HINT_DISABLED=true` on unconfigured hosts, and never run `aws configure agent-toolkit --yes`.

## Azure

- **Auth and bounds**: Use MFA (`--use-device-code` headless) or CI OIDC WIF, verify `az account show`, pass `--subscription <id>`, `--only-show-errors`, and `AZURE_CORE_COLLECT_TELEMETRY=false`, pair `--query` with Resource Graph `limit`, and flag partial inventory.
- **Credential bans**: Never run `get-access-token`, `keyvault secret show`, `storage account keys list`, or `acr credential show`.

## Cloudflare

- **Package collision & scoping**: Always add `"npm:cf" = "latest"` in `mise.toml` and run `mise lock && mise install` (bare `cf` installs Cloud Foundry), export `CF_SEND_TELEMETRY=0`, pass `--profile <name>`, `-z <zone>`, and `-q` (`CF_QUIET=1`), and inspect `cf -q schema` before mutating.
- **Secret and stdin traps**: Pass a `0600` temp JSON file to `--secrets @<tmpfile>` (never `--text` or dotenv), and never pipe stdin into `cf deploy` because it skips prompts.

## Databricks

- **Auth and scoping**: Prefer OAuth U2M or CI `github-oidc` WIF (`id-token: write`), verify `databricks current-user me`, pass `--profile`, `--target`, and `--limit`, align local/CI CLI versions, and gitignore `plan.json`.
- **Bundle & skill safety**: Set `DATABRICKS_BUNDLE_STRICT_PROFILE_MATCH=1` on untrusted bundles (omit in CI without `~/.databrickscfg`), and vet `databricks skills` snapshots per [vendor-skills](../agent-harnesses/references/vendor-skills.md).

## Resend

- **Auth and quiet JSON**: Check `resend auth list -q` (`-q` suppresses spinners and implies `--json`), pass `-p <name>` or `RESEND_PROFILE`, inject `RESEND_API_KEY` via [fnox](../mise/references/fnox.md) (keeping `~/.config/resend/credentials.json` human-only, never `--api-key`, `--insecure-storage`, or `RESEND_CREDENTIAL_STORE=file`), and note `RESEND_API_KEY` and `RESEND_PROFILE` override stored defaults.
- **Send and delivery checks**: Shape copy with [humanize](../humanize/SKILL.md), scan payloads with `betterleaks stdin --redact=100 --no-banner`, require approval before any `emails send`, `broadcasts`, `automations`, `domains`, `templates`, `webhooks`, `api-keys`, `suppressions`, or `oauth-grants` write, and inspect `resend domains list -q`, `suppressions list -q`, and `logs list -q` before retrying failed sends.

## Documentation

- [workstation](../workstation/SKILL.md)
- [infra](../infra/SKILL.md)
