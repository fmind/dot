---
name: cloud-ops
description: "Non-GCP cloud/SaaS CLIs: acli (Jira/Confluence), aws, cf (Cloudflare), databricks/genie, hf, pup (Datadog)."
---

# Cloud & Service CLIs

Operate non-GCP cloud, data, observability, and SaaS CLIs safely with explicit account, profile, and region pins, bounded JSON reads, secret-safe auth, and approval gates before mutations.

## Routing and install scope

### Tool installation

- **Global tools in `fmind/dot`**: `acli`, `databricks`/`genie`, and `hf` install globally.
- **Project-pinned tools**: Pin `aws`, `npm:cf` (bare `cf` installs Cloud Foundry), and `github:DataDog/pup` per project (`mise use --pin ...`) or host.

### Adjacent connectors

- **Other providers**: Use [gcloud](../gcloud/SKILL.md) for GCP, [gws](../gws/SKILL.md) for Google Workspace, and [github](../github/SKILL.md) for GitHub.

## Task guides

<!-- guides:start -->

- [acli](references/acli.md): Search, update Jira and Confluence with acli.
- [aws](references/aws.md): Operate AWS accounts, SSO, IAM, S3, and ECS via aws.
- [cf](references/cf.md): Manage Cloudflare DNS, zones, Workers, Pages, R2, D1, Zero Trust: cf.
- [databricks](references/databricks/GUIDE.md): Operate Databricks bundles, jobs, pipelines, Unity Catalog, genie.
- [hf](references/hf.md): Operate Hugging Face models, datasets, Spaces, jobs: hf.
- [pup](references/pup.md): Query Datadog logs, metrics, traces, monitors, incidents, LLM: pup.

<!-- guides:end -->

## Documentation

- Companion skills: [gcloud](../gcloud/SKILL.md), [gws](../gws/SKILL.md), [dot-cli](../dot-cli/SKILL.md), [infra](../infra/SKILL.md).
