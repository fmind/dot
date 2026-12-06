---
name: docs
description: "Sync README, AGENTS.md, and docs. Write PRDs, ADRs/RFCs, runbooks, and postmortems. Build Zensical sites and migrate MkDocs/Hugo."
license: MIT
metadata:
  kind: collection
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/docs
  created: "2026-11-21"
  updated: "2026-12-05"
---

# Documentation

Keep `docs/` and `README.md` focused on user experience (guides, tutorials, API usage, and Zensical sites), keep `AGENTS.md` a lean repo constitution, and use concise PRDs ([spec-prd](references/spec-prd.md)), durable ADRs/RFCs ([adr-rfc](references/adr-rfc.md)), or operational runbooks and postmortems ([runbook-postmortem](references/runbook-postmortem.md)) where needed. Living behavioral specs live in each stack's executable black-box acceptance tests (`tests/acceptance/` with `allure-pytest` in [python/testing](../python/references/testing/references/acceptance.md), or native suites like `tofu test`, Playwright, and dbt tests elsewhere). Apply [humanize](../humanize/SKILL.md) for prose and visuals (default to a 1-page brief, and escalate to formal depth only when asked).

## Task guides

<!-- guides:start -->

- [adr-rfc](references/adr-rfc.md): Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback.
- [repository](references/repository/GUIDE.md): Sync README, AGENTS.md, repo docs with verified behavior.
- [runbook-postmortem](references/runbook-postmortem.md): Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems.
- [site](references/site/GUIDE.md): Build Zensical docs, courses, and API sites, deploy Pages, or migrate MkDocs/Hugo.
- [spec-prd](references/spec-prd.md): Write evidence-backed PRDs and feature specs with falsifiable metrics, non-goals, edge states, and acceptance criteria.

<!-- guides:end -->

## Documentation

- Companions: [humanize](../humanize/SKILL.md), [project-setup](../agent-harnesses/references/project-setup.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [mise](../mise/SKILL.md).
