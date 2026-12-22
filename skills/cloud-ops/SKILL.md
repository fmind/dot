---
name: cloud-ops
description: "Non-GCP cloud/SaaS CLIs: acli (Jira/Confluence), aws, az (Azure), cf (Cloudflare), databricks/genie, hf, pup (Datadog)."
---

# Cloud & Service CLIs

Operate non-GCP cloud, data, observability, and SaaS CLIs safely with explicit account, profile, and region pins.

Keep reads bounded as JSON, use secret-safe auth, and require approval before mutations.

## Routing and install scope

### Tool installation

- **Global tools in `fmind/dot`**: Only `hf` (`pypi:huggingface_hub`) installs globally.
- **Host-local or project-pinned tools**: Pin `acli`, `awscli`, `azure-cli`, `npm:cf`, `databricks-cli`, `github:databricks/genie-code-cli`, and `github:DataDog/pup` per project (`mise use --pin`).
- **Cloud Foundry collision**: Always install `npm:cf` because bare `cf` installs Cloud Foundry.
- **Host-local config**: Put per-host installs in unmanaged `~/.config/mise/config.local.toml` per [tool-versions](../mise/references/tool-versions.md#host-local-tools).

### Adjacent connectors

- **Google Cloud**: Use [gcloud](../gcloud/SKILL.md) for GCP.
- **Google Workspace**: Use [gws](../gws/SKILL.md) for Gmail, Drive, Docs, Sheets, Slides, Calendar, and Chat.
- **GitHub**: Use [github](../github/SKILL.md) for GitHub repositories, issues, PRs, and Actions.

## Task guides

<!-- guides:start -->

- [acli](references/acli.md): Search, update Jira and Confluence with acli.
- [aws](references/aws.md): Operate AWS accounts, SSO, IAM, S3, and ECS via aws.
- [az](references/az.md): Operate Azure subscriptions, Entra ID, AKS, Key Vault, and AI Foundry via az.
- [cf](references/cf.md): Manage Cloudflare DNS, zones, Workers, Pages, R2, D1, Zero Trust: cf.
- [databricks](references/databricks.md): Operate Databricks bundles, jobs, pipelines, Unity Catalog, and Genie spaces.
- [genie](references/genie.md): Run local Genie Code CLI (genie) workflows safely with profiles, sandboxes, and MCP secrets.
- [hf](references/hf.md): Operate Hugging Face models, datasets, Spaces, jobs: hf.
- [pup](references/pup.md): Query Datadog logs, metrics, traces, monitors, incidents, LLM: pup.

<!-- guides:end -->

## Documentation

- [dot-cli](../dot-cli/SKILL.md)
- [infra](../infra/SKILL.md)
