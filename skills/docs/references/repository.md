---
name: repository
description: "Sync README, AGENTS.md, and plain repo docs with verified behavior."
---

# Repository Documentation

Keep human and agent docs aligned with live code, with one canonical owner per claim following the [3-stage ladder](../SKILL.md#routing).

## Ownership boundaries

| Surface     | Canonical owner    | Scope                                                             |
| ----------- | ------------------ | ----------------------------------------------------------------- |
| `README.md` | Front door         | Value pitch, overview diagram, verified quickstart, links         |
| `AGENTS.md` | Agent constitution | Repo invariants, safe local commands, top-level router            |
| `claims/`   | Executable spec    | Public behavioral guarantees, refusals, `CONTEXT.md` non-goals    |
| `docs/*.md` | Operational guides | Install, configuration, architecture, Day-2 operations, decisions |

Link to `claims/`, `--help`, `pkg.go.dev`, or `mise.toml` instead of duplicating flags, contracts, or tasks, and keep CLI `--help` and error strings compliant with [humanize](../../humanize/SKILL.md) (no repeated global qualifiers or middot-chained boilerplate examples).

## Workflow

1. **Inventory surfaces**: Check `README.md`, root and nested `AGENTS.md`, `docs/`, `.github/*.md`, `--help`, `.agents/skills/*/SKILL.md`, and product `skills/*/SKILL.md`.
1. **Verify live behavior**: Cross-check entry points, source, tests, manifests, `mise` tasks, hooks, CI, and `--help` for every path, flag, and example.
1. **Route edits**: Use [humanize](../../humanize/SKILL.md) and the README/docs rules below for human docs, and the `AGENTS.md` schema below for agent instructions.
1. **Gate and verify**: Run only checks matching touched surfaces (`dprint check`, `lychee --offline`, `typos`, plain `vale` merging global `~/.config/vale/.vale.ini` with any local `.vale.ini` where local wins, `mermaid render`, or local `dot context --check`), requesting [subagent](../../subagent/SKILL.md) review only on major public rewrites or explicit asks.
1. **Report honestly**: Separate local checks, CI, deploy, and publication status, noting any unverified external claims.

```bash
dprint check
lychee --offline --no-progress --include-fragments=full <files>
vale --output=line <files>
# when editing diagrams or agent instructions locally:
mermaid render --format svg --warnings >/dev/null < diagram.mmd
dot context --check
```

## README standard

Preserve existing client README layouts. On greenfield repos, answer **Is this for me? What will I get? How do I use it?** using the section order below with no manual ToC:

1. **Banner SVG (optional, flagship/public repos)**: Centered SVG (`logo`, name, tagline on a transparent outer canvas per `~/.agents/DESIGN.md` or client brand) at `docs/assets/banner.svg` (or `.github/assets/banner.svg` in chezmoi repos).
1. **`# Title` and badges**: Project name plus 3 to 5 evidence-backed badges (table below).
1. **Description**: 1 to 3 short plain sentences, one per paragraph.
1. **Overview diagram (optional, flagship/public repos)**: One compact inline `flowchart LR` or `mindmap` per [mermaid](../../diagrams-as-code/references/mermaid.md) only when it clarifies structure.
1. **`## Features`**: 3 to 5 bold-led single-line bullets of concrete outcomes.
1. **`## Prerequisites` (optional)**: Omit for static single binaries, or use a short table.
1. **`## Install`**: Copyable install command and smoke check.
1. **`## Usage`**: Real commands linking `--help`, `pkg.go.dev`, `claims/`, or `docs/*.md`.
1. **`## Development`**: Key `mise` tasks in a short table.
1. **`## Security`**: Link `https://github.com/<owner>/<repo>/security/policy` on public repos (omit on private repos without `SECURITY.md`).
1. **`## License`**: Link `[MIT](LICENSE)` (or the repo license) with copyright line.

Skip hype, `"Try it in 30 seconds"`, and `foo/bar` examples. Separate sentences with blank lines (`dprint` merges adjacent lines) and keep lines around ~120 chars.

### Badges by repo type

| Repo type                        | Recommended badges (3 to 5 max)                  | Notes                                             |
| :------------------------------- | :----------------------------------------------- | :------------------------------------------------ |
| **Private / Lean**               | None, or `CI` if Actions runs                    | Skip third-party shields.io badges                |
| **Go library or CLI + library**  | `CI`, `Go Reference`, `Release`, `Go`, `License` | Drop `Go Reference` without public API            |
| **Python package**               | `CI`, `PyPI`, `Python`, `License` (opt. `Docs`)  | Add `PyPI`/`Python` only after publish            |
| **Dotfiles / standalone binary** | `CI`, `Release`, `License`                       | Skip runtime badges listed in prerequisites       |
| **Web app / service**            | `CI`, `Release` (if tagged), `License` (public)  | Derive compatibility badges from checked metadata |

## Flat starter set (`docs/*.md`)

Add only files the repo earns past ~250 lines, linking siblings with relative `.md` paths and avoiding Zensical-only syntax:

- **`docs/install.md`**: Prerequisites, platform setup, and auth past `README.md`.
- **`docs/configuration.md`**: Config files, env vars, defaults, and secret boundaries.
- **`docs/architecture.md`**: 1 to 2 page stable map covering system context, runtime flows, package layers, and invariants (no line numbers or volatile symbols).
- **`docs/operations.md`**: Day-2 upgrades, backups, and troubleshooting, graduating to `docs/runbooks/<service>.md` for multi-service ops.
- **`docs/decisions/NNNN-<slug>.md`**: Immutable ADRs per [adr-rfc](adr-rfc.md).

### Architecture doc diagrams

Use C4 as a zoom-level mental model (never Mermaid experimental `C4Context` syntax) and cap `docs/architecture.md` at 3 plain Mermaid diagrams per [mermaid](../../diagrams-as-code/references/mermaid.md):

| View               | Role          | Diagram type                    | When to include                                                              |
| :----------------- | :------------ | :------------------------------ | :--------------------------------------------------------------------------- |
| **System context** | C1 Context    | `flowchart LR`                  | Always: callers, system boundary, untrusted externals, and dashed edges      |
| **Containers**     | C2 Containers | `flowchart LR`                  | Multi-service or infra repos only (skip on single binaries or libraries)     |
| **Runtime flows**  | Dynamic view  | `sequenceDiagram` / `flowchart` | Always: 1 to 2 core request, pipeline, or protocol paths with failure tiers  |
| **Package layers** | C3 Components | `flowchart TB`                  | Single binaries or layered services, drift-checked from real package imports |

- **Pair maps with `claims/`**: Follow each diagram with a compact table mapping components and boundaries to `claims/*.md` modules and `claims/CONTEXT.md` budgets so `lychee --offline` guards links and specs stay single-owner.
- **Separate intent from structure**: Keep C1, C2, and runtime flows hand-authored and abstract, while drift-checking C3 package maps from real imports per [Go testing](../../go/references/testing.md#architecture-and-layer-tests).
- **Validate Mermaid locally**: Run the workstation `mermaid render --format svg --warnings` check when editing diagrams instead of adding Node to pure Go or Python CI.

## AGENTS.md guidance

Split global persona (personal defaults), project `AGENTS.md` (repo invariants), and skills (reusable procedures). Lead rules with `**<2-6 word rule>**: <detail>`.

### Global persona

- **Ground in real corrections**: Derive rules from explicit user requests and repeated corrections, never transcript dumps.
- **Keep cross-cutting standards**: Hold communication, autonomy, security, taste, and done criteria globally while leaving tool manuals in skills.
- **Dry-run scenarios**: Verify dirty-tree fixes, read-only reviews, authorized releases, blocked gates, and stop requests each yield one clear action.

### Project `AGENTS.md`

Keep one shared `AGENTS.md` at 50 lines max within the local token budget in [daily-workflows](../../workstation/references/daily-workflows.md#context-budgets), never duplicated into host files or referencing workstation-only `dot` commands:

1. **Intro (2 sentences)**: Two single-sentence paragraphs stating what the project does and its vision or scope boundary.
1. **`## Principles`**: Use flat bold-led bullets for durable architecture, UX, safety, and authority invariants (optional `###` only under 50 lines, no versions or symbols), referencing tenet trade-offs per [balancing](../../subagent/references/balancing.md).
1. **`## Commands`**: Verified safe local `mise` tasks and focused test commands, using a 1-line pre-release checklist on standard Go, GoReleaser, or PyPI repos and routing only bespoke multi-step deploys or releases to `.agents/skills/`.
1. **`## Layout`**: Route directories, test and privacy boundaries, `README.md`, `SECURITY.md`, `docs/`, `docs/decisions/`, `claims/`, and `.agents/skills/` (group more than 8 repo skills under one collection skill).
1. **`## Gotchas` (optional)**: Add after `## Layout` only for sharp repo-specific footguns that do not fit as principles, and delete copied global rules or dead tasks.

## Gotchas

- **Regenerate, never hand-edit**: Regenerate generated docs instead of patching outputs, preserving public anchors and excluding secrets or session state.
- **Portable Markdown**: Use `1.` lists, tagged fences, relative or `~`-relative paths, and doc URL comments below any config schema directive.
- **Guard `$` tokens**: Wrap `$` tokens in inline code or split lines because `dprint-plugin-markdown` parses two bare `$` chars on one line as inline LaTeX math and mangles adjacent backticks.
- **Audit backticks**: Check instruction docs for escaped, unmatched, or adjacent backticks after formatting.
