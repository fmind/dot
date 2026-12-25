---
name: docs
description: "Sync README, AGENTS.md, and docs. Write PRDs, ADRs/RFCs, runbooks, postmortems, and executable claim specs. Build Zensical sites and migrate MkDocs/Hugo."
---

# Documentation

Keep `docs/` and `README.md` focused on user experience and keep `AGENTS.md` a lean repo constitution.

Apply [humanize](../humanize/SKILL.md) for prose and visuals, defaulting to a 1-page brief and escalating to formal depth only when asked.

## Routing

### Repositories and sites

- **3-stage ladder**: Start with `README.md` only and split into plain GitHub-rendered `docs/*.md` past ~250 lines.
- **Zensical opt-in**: Add a Zensical site only when search, multi-page navigation, or generated Python API docs earn it.
- **User docs and repo sync**: Use [repository](references/repository/GUIDE.md) for `README.md`, plain `docs/*.md`, and `AGENTS.md`.
- **Documentation sites**: Use [site](references/site/GUIDE.md) for opt-in Zensical sites and MkDocs or Hugo migrations. Discourage Zensical by default on simple projects and Go repos.

### Specs, decisions, and operations

- **Specs and decisions**: Use [spec-prd](references/spec-prd.md) for concise PRDs, [adr-rfc](references/adr-rfc.md) for durable ADRs and RFCs, and [api-design](../engineering/references/api-design.md) for HTTP/RPC wire contracts.
- **Operations**: Use [runbook-postmortem](references/runbook-postmortem.md) for operational runbooks and postmortems.
- **Executable behavior specs**: Use [spec](references/spec/GUIDE.md) to turn informal specs into drafts, visual maps, and `pytest-claims` or `go-claims` suites.

## Task guides

<!-- guides:start -->

- [adr-rfc](references/adr-rfc.md): Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback.
- [repository](references/repository/GUIDE.md): Sync README, AGENTS.md, repo docs with verified behavior.
- [runbook-postmortem](references/runbook-postmortem.md): Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems.
- [site](references/site/GUIDE.md): Build Zensical docs, courses, and API sites, deploy Pages, or migrate MkDocs/Hugo.
- [spec-prd](references/spec-prd.md): Write evidence-backed PRDs and feature specs with falsifiable metrics, non-goals, edge states, and acceptance criteria.
- [spec](references/spec/GUIDE.md): Turn informal specs into drafts, Mermaid maps, executable claims (pytest-claims/go-claims), and diffs.

<!-- guides:end -->

## Documentation

- [Google Developer Documentation Style Guide](https://developers.google.com/style)
- [humanize](../humanize/SKILL.md)
- [project-setup](../agent-harnesses/references/project-setup.md)
- [diagrams-as-code](../diagrams-as-code/SKILL.md)
- [mise](../mise/SKILL.md)
