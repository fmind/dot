---
name: cloud-ops
description: "Non-GCP cloud/SaaS CLIs: acli (Jira/Confluence), aws/az, cf (Cloudflare), databricks (+genie), hf, pup (Datadog)."
---

# Cloud & Service CLIs

Operate non-GCP cloud, data, observability, and SaaS CLIs safely with explicit account, profile, and region pins.

## Shared Guardrails

- **Project-pinned installs**: None of these CLIs install globally in `fmind/dot`.
- Pin per project with `mise use --pin`: `acli`, `awscli`, `azure-cli`, `npm:cf`, `databricks-cli`, `github:databricks/genie-code-cli`, `pypi:huggingface_hub`, `github:DataDog/pup`.
- Put host-local installs in `~/.config/mise/config.local.toml` per [tool-versions](../mise/references/tool-versions.md#host-local-tools).
- **Cloud Foundry collision**: Always install `npm:cf` because bare `cf` installs Cloud Foundry.
- **Identity, scoping, and bounds**: Verify caller identity first, pass explicit profile/project/region flags on every call, keep reads bounded as JSON, and never dump credentials or tokens into stdout/logs.
- **Gate mutations**: Require explicit approval before IAM/RBAC edits, deploys, network/firewall rules, storage writes, billing calls, or deletes.

## Adjacent Connectors

- **Google Cloud**: Use [gcloud](../gcloud/SKILL.md) for GCP.
- **Google Workspace**: Use [gws](../gws/SKILL.md) for Gmail, Drive, Docs, Sheets, Slides, Calendar, and Chat.
- **GitHub**: Use [github](../github/SKILL.md) for GitHub repositories, issues, PRs, and Actions.

## Task guides

<!-- guides:start -->

- [acli](references/acli.md): Search, update Jira and Confluence with acli.
- [aws-azure](references/aws-azure.md): Operate AWS (aws) and Azure (az) accounts, IAM/Entra, SSO/OIDC, storage, and compute safely.
- [cf](references/cf.md): Manage Cloudflare DNS, zones, Workers, Pages, R2, D1, Zero Trust: cf.
- [databricks](references/databricks.md): Operate Databricks bundles, jobs, Unity Catalog, Genie spaces, and local genie Code CLI.
- [hf](references/hf.md): Operate Hugging Face models, datasets, Spaces, jobs: hf.
- [pup](references/pup.md): Query Datadog logs, metrics, traces, monitors, incidents, LLM: pup.

<!-- guides:end -->

## Documentation

- [dot-cli](../dot-cli/SKILL.md)
- [infra](../infra/SKILL.md)
