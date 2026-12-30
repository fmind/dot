---
name: cloud-ops
description: "Non-GCP cloud, data, and email CLIs: aws, az, cf (Cloudflare), databricks, resend."
---

# Cloud, Data & Email CLIs

Operate non-GCP cloud, data, and **Resend** email CLIs safely with explicit account, profile, and region pins.

## Shared Guardrails

- **Project-pinned installs**: Pin cloud CLIs per project with `mise use --pin` instead of assuming global installs (`resend` is global, and `mise registry` shows backend prefixes).
- Put host-local installs in `~/.config/mise/config.local.toml` per [dot-cli isolation](../dot-cli/references/isolation.md).
- **Cloud Foundry collision**: Always install `npm:cf` because bare `cf` installs Cloud Foundry.
- **Identity and bounds**: Verify caller identity first, pass explicit profile/project/region flags on every call, keep reads bounded as JSON, and never dump tokens.
- **Gate mutations**: Require explicit approval before IAM/RBAC edits, deploys, network/firewall rules, storage writes, billing calls, or deletes.

## Adjacent Connectors

- **Google Cloud**: Use [gcloud](../gcloud/SKILL.md) for GCP.
- **Google Workspace**: Use [gws](../gws/SKILL.md) for Gmail, Drive, Docs, Sheets, Slides, Calendar, and Chat.
- **GitHub**: Use [github](../github/SKILL.md) for repositories, issues, PRs, and Actions.

## Task guides

<!-- guides:start -->

- [cloud-data](references/cloud-data.md): Operate AWS, Azure, Cloudflare (npm:cf), and Databricks CLIs with identity, scoping, and secret guardrails.
- [resend](references/resend.md): Operate Resend CLI for email, domains, templates, webhooks, logs, and security checks with send guardrails.

<!-- guides:end -->

## Documentation

- [dot-cli](../dot-cli/SKILL.md)
- [infra](../infra/SKILL.md)
