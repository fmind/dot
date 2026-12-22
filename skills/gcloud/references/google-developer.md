---
name: google-developer
description: "Find Google developer docs and vendor skills (google/skills) across Cloud, Ads, Analytics, and Identity."
---

# Google Developer Catalog

Discover vendor skills in [google/skills](https://github.com/google/skills).

Local owners stay authoritative: [gcloud](../SKILL.md), [cloud-run](cloud-run/GUIDE.md), [infra](../../infra/SKILL.md), [gws](../../gws/SKILL.md), [agent-harnesses](../../agent-harnesses/SKILL.md), [agent-frameworks](../../agent-frameworks/SKILL.md), and [orchestration-and-competitions](../../mlops/references/orchestration-and-competitions.md).

## Workflow

### 1. Filter `index.json` by product keyword

- Query the catalog index directly by product keyword before fetching any skill package.

```bash
curl -fsSL --max-time 10 https://raw.githubusercontent.com/google/skills/main/index.json \
  | jq -r '.skills[] | select((.name + " " .description) | test("bigquery"; "i")) | .name'
```

### 2. Audit before installing

- Review an immutable snapshot and install project-scoped skills only per [vendor-skill policy](../../agent-harnesses/references/vendor-skills.md).
- Preview its colliding `gcloud` guardrail skill without installing it per [name collisions](../../agent-harnesses/references/vendor-skills.md#name-collisions), then cross-check official docs.

| Task                                         | Catalog group and selection                              |
| -------------------------------------------- | -------------------------------------------------------- |
| Compute, data, AI, GKE, operations, security | `cloud`: pair product skill with CLI/auth guardrails.    |
| Advertising APIs and SDKs                    | `ads`: Ads API, Data Manager, Mobile Ads, IMA.           |
| Analytics reporting or configuration         | `analytics`: Data API (reports) vs Admin API (settings). |
| Sign in with Google or token binding         | `identity`: web Sign-In and DPoP.                        |
| Other Google products or docs lookup         | `developers`: `retrieving-developer-knowledge`.          |

## Gotchas

- **Ads spend and credentials**: Keep developer tokens and OAuth secrets out of argv and logs, and test on sandbox accounts with `validate_only` before authorized live campaign edits.
- **Analytics IDs and quotas**: API numeric property IDs differ from `G-...` measurement IDs, so bound queries and keep sensitive exports out of Git.
- **Install individual skills, never full host plugins**: Keep hooks, MCP servers, and permissions separate.

## Documentation

- [google/skills](https://github.com/google/skills)
- [google/skills commits](https://github.com/google/skills/commits/main)
- [Google for Developers](https://developers.google.com)
