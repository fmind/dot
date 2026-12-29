---
name: cloud-ops
description: "Non-GCP cloud/SaaS CLIs: acli (Jira/Confluence), aws/az, cf (Cloudflare), databricks (+genie), hf, pup (Datadog)."
---

# Cloud & Service CLIs

Operate non-GCP cloud, data, observability, and SaaS CLIs safely with explicit account, profile, and region pins.

## Shared Guardrails

- **Project-pinned installs**: None of these CLIs install globally in `fmind/dot`.
- Pin per project with `mise use --pin`: `acli`, `awscli`, `azure-cli`, `npm:cf`, `databricks-cli`, and `pypi:huggingface_hub`.
- Also pin `github:databricks/genie-code-cli` and `github:DataDog/pup` per project when needed.
- Put host-local installs in `~/.config/mise/config.local.toml` per [tool-versions](../mise/references/tool-versions.md#host-local-tools).
- **Cloud Foundry collision**: Always install `npm:cf` because bare `cf` installs Cloud Foundry.
- **Identity and bounds**: Verify caller identity first, pass explicit profile/project/region flags on every call, keep reads bounded as JSON, and never dump tokens.
- **Gate mutations**: Require explicit approval before IAM/RBAC edits, deploys, network/firewall rules, storage writes, billing calls, or deletes.

## Adjacent Connectors

- **Google Cloud**: Use [gcloud](../gcloud/SKILL.md) for GCP.
- **Google Workspace**: Use [gws](../gws/SKILL.md) for Gmail, Drive, Docs, Sheets, Slides, Calendar, and Chat.
- **GitHub**: Use [github](../github/SKILL.md) for repositories, issues, PRs, and Actions.

## Task guides

<!-- guides:start -->

- [cloud-data](references/cloud-data.md): Operate AWS, Azure, Cloudflare (npm:cf), and Databricks (+genie) CLIs with identity, scoping, and secret guardrails.
- [saas-ops](references/saas-ops.md): Operate Atlassian (acli), Hugging Face (hf), and Datadog (pup) CLIs safely with bounded reads and secret guards.

<!-- guides:end -->

## Documentation

- [dot-cli](../dot-cli/SKILL.md)
- [infra](../infra/SKILL.md)
