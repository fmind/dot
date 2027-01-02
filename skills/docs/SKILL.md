---
name: docs
description: "Sync README, AGENTS.md, and docs. Write PRDs, ADRs/RFCs, runbooks, postmortems, claim specs, and Zensical sites."
---

# Documentation

Keep `README.md` a short human front door, keep `AGENTS.md` a lean repo constitution, and keep reference docs and specs inside code so nothing drifts on the side.

Apply [humanize](../humanize/SKILL.md) for prose and visuals, defaulting to a 1-page brief and escalating to formal depth only when asked.

## Routing

- **Code-first default**: Put human orientation in `README.md`, API docs in code (`go doc`/`pkg.go.dev` or Python docstrings/`pydoc`), behavioral specs in `claims/` (`go-claims` or `pytest-claims`), CLI reference in `--help`, and consumer agent guides in `skills/<name>/SKILL.md`.
- **Avoid sidecar docs**: Do not create `docs/*.md` or separate spec files outside code when code, tests, schemas, or `claims/` can own the truth.
- **Exceptions only when earned**: Add plain `docs/*.md` only for non-code context (decisions, runbooks, or product/vision strategy), and Zensical only for an explicit hosted site (such as a course).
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
