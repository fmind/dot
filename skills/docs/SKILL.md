---
name: docs
description: "Sync README, AGENTS.md, repo docs; write PRDs and ADRs/RFCs; build Zensical sites, migrate MkDocs/Hugo."
license: MIT
metadata:
  kind: collection
  author: Médéric HURIER (Fmind)
  source: github.com/fmind/dot/tree/main/skills/docs
  created: "2026-11-21"
  updated: "2026-12-05"
---

# Documentation

Keep `docs/` and `README.md` focused on user experience (guides, tutorials, API usage, and Zensical sites), keep `AGENTS.md` a lean repo constitution, and use concise PRDs ([spec-prd](references/spec-prd.md)) or durable ADRs/RFCs ([adr-rfc](references/adr-rfc.md)) for scope, non-goals, and architectural decisions. Living behavioral specs live in each stack's executable black-box acceptance tests (`tests/acceptance/` with `allure-pytest` in [python/testing](../python/references/testing/references/acceptance.md), or native suites like `tofu test`, Playwright, and dbt tests elsewhere); operational runbooks and postmortems live in [sre](../sre/SKILL.md). Apply [humanize](../humanize/SKILL.md) for prose and visuals (1-page brief default; escalate to formal depth only when asked).

## Task guides

<!-- guides:start -->

- [adr-rfc](references/adr-rfc.md): Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback.
- [repository](references/repository/GUIDE.md): Sync README, AGENTS.md, repo docs with verified behavior.
- [site](references/site/GUIDE.md): Build Zensical docs, courses, and API sites; deploy Pages or migrate MkDocs/Hugo.
- [spec-prd](references/spec-prd.md): Write evidence-backed PRDs and feature specs with falsifiable metrics, non-goals, edge states, and acceptance criteria.

<!-- guides:end -->

## Documentation

- Companions: [sre](../sre/SKILL.md), [humanize](../humanize/SKILL.md), [project-setup](../agent-harnesses/references/project-setup.md), [diagrams-as-code](../diagrams-as-code/SKILL.md), [mise](../mise/SKILL.md).
