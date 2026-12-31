---
name: docs
description: "Sync README, AGENTS.md, and docs. Write PRDs, ADRs/RFCs, runbooks, postmortems, claim specs, and Zensical sites."
---

# Documentation

Keep `docs/` and `README.md` focused on user experience and keep `AGENTS.md` a lean repo constitution.

Apply [humanize](../humanize/SKILL.md) for prose and visuals, defaulting to a 1-page brief and escalating to formal depth only when asked.

## Routing

- **3-stage ladder**: Start with `README.md` only, then split into plain `docs/*.md` past ~250 lines.
- Add Zensical only when search, multi-page nav, or Python API docs earn it.
- **Go repos**: Stay on plain `docs/*.md` plus `pkg.go.dev`, adding Zensical only for a flagship hosted site.
- **Wire contracts**: Delegate HTTP/RPC schemas to [api-design](../engineering/references/api-design.md).

## Task guides

<!-- guides:start -->

- [adr-rfc](references/adr-rfc.md): Write lightweight ADRs and architecture RFCs with scale bounds, alternatives, failure modes, and rollback.
- [repository](references/repository.md): Sync README, AGENTS.md, and plain repo docs with verified behavior.
- [runbook-postmortem](references/runbook-postmortem.md): Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems.
- [site](references/site.md): Build Zensical docs and Python API sites and deploy GitHub Pages.
- [spec](references/spec.md): Write PRDs, feature briefs, Mermaid maps, and executable claim specs.

<!-- guides:end -->

## Documentation

- [humanize](../humanize/SKILL.md)
- [agent-harnesses/project-setup](../agent-harnesses/references/project-setup.md)
- [diagrams-as-code](../diagrams-as-code/SKILL.md)
- [mise](../mise/SKILL.md)
