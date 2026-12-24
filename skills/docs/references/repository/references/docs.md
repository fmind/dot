# Plain Repository Docs

Keep plain `docs/*.md` files operational, flat, and demand-driven once `README.md` outgrows ~250 lines, while `claims/` owns executable behavioral specs.

## Ownership Boundaries

| Surface     | Canonical owner    | Scope                                                             |
| ----------- | ------------------ | ----------------------------------------------------------------- |
| `README.md` | Front door         | Value pitch, 1-row overview diagram, verified quickstart, links   |
| `AGENTS.md` | Agent constitution | Repo invariants, safe local commands, top-level router            |
| `claims/`   | Executable spec    | Public behavioral guarantees, refusals, `CONTEXT.md` non-goals    |
| `docs/*.md` | Operational guides | Install, configuration, architecture, Day-2 operations, decisions |

- **One owner per fact**: Link to `claims/`, `--help`, `pkg.go.dev`, or `mise.toml` instead of duplicating flags, contracts, or tasks.
- **Demand-driven files**: Keep `docs/` flat and split by distinct reader intent (typically around ~250 lines), never as a blind cliff, while keeping `README.md` linked straight to every owner.

## Flat Starter Set

Add only the files the repository actually earns instead of empty scaffolds.

- **`docs/install.md`**: Prerequisites, platform setup, and authentication once install steps outgrow `README.md`.
- **`docs/configuration.md`**: Config files, environment variables, defaults, and secret boundaries.
- **`docs/architecture.md`**: Living 1 to 2 page system map, package layout, and trust boundaries.
- **`docs/operations.md`**: Day-2 upgrades, backups, and troubleshooting, graduating to `docs/runbooks/<service>.md` for multi-service production ops.
- **`docs/decisions/NNNN-<slug>.md`**: Immutable ADRs for irreversible or cross-cutting choices per [adr-rfc](../../adr-rfc.md).

## Architecture Guide

Keep `docs/architecture.md` to 1 or 2 pages describing stable shape using the [architecture starter](../templates/architecture.md), never exact line numbers or volatile symbol listings.

- **Bird's-eye mental model**: Open with a compact `flowchart LR` (or `mindmap` for a quick capability overview, verified in dark mode) showing inputs, core components, and external trust boundaries.
- **Stage 2 diagram home**: Graduate multi-diagram views (`sequenceDiagram`, `stateDiagram-v2`, `erDiagram`) from draft briefs into `docs/architecture.md` as the repo grows, keeping `README.md` to one top-level overview.
- **Package map and invariants**: Map top-level packages or directories to responsibilities and invariants not to break, linking to `docs/decisions/` and to `claims/` when present.

## Mermaid and Plain Markdown Hygiene

- **Five classic types by default**: Default to `flowchart`, `sequenceDiagram`, `stateDiagram-v2`, `erDiagram`, and `classDiagram` per [mermaid](../../../../diagrams-as-code/references/mermaid/GUIDE.md) so GitHub and Zensical dark modes theme cleanly.
- `mindmap` is also allowed as a compact top-level `README.md` overview once dark-mode rendering is checked.
- **Small, semantic diagrams**: Answer one question in roughly 10 to 12 nodes with meaningful node IDs, and move flags, schemas, and claim IDs to tables below.
- **Skip diagrams for linear procedures**: Use numbered steps and copyable commands in `docs/install.md`, `docs/configuration.md`, and troubleshooting checklists.
- **Portable GitHub Markdown**: Use plain bold callouts or standard GitHub alerts, avoid Zensical-only syntax, and link siblings with relative `.md` paths.

## Verification

Run formatting, link, and strict diagram checks after editing `README.md` or `docs/*.md`.

```bash
dprint check
lychee --no-progress --include-fragments=full README.md docs/
# when diagrams change:
mermaid render --format svg --warnings >/dev/null < diagram.mmd
```

## Documentation

- [repository](../GUIDE.md)
- [readme](readme.md)
- [adr-rfc](../../adr-rfc.md)
- [runbook-postmortem](../../runbook-postmortem.md)
- [mermaid](../../../../diagrams-as-code/references/mermaid/GUIDE.md)
- [ARCHITECTURE.md by matklad](https://matklad.github.io/2021/02/06/ARCHITECTURE.md.html)
