---
name: repository
description: "Sync README, AGENTS.md, and plain repo docs with verified behavior."
---

# Repository Documentation

Keep human and agent docs aligned with live code, with one canonical owner per claim following the [code-first routing](../SKILL.md#routing).

Avoid sidecar docs and specs outside code: AI agents read live code, `go doc`, `--help`, schemas, and `claims/` directly, while humans only need a short `README.md` to decide whether to adopt the project and hand it to their agent.

## Ownership boundaries

| Surface               | Canonical owner    | Scope                                                             |
| --------------------- | ------------------ | ----------------------------------------------------------------- |
| `README.md`           | Human front door   | Value pitch, overview diagram, verified quickstart, links         |
| `AGENTS.md`           | Contributor agents | High-level principles, concrete commands and layout router        |
| `skills/*/SKILL.md`   | Consumer agents    | Compact install, usage, and refusal playbook (`gh skill install`) |
| `doc.go` / docstrings | API reference      | `go doc`/`pkg.go.dev` or `pydoc` types, examples, and quickstart  |
| `claims/`             | Executable spec    | Public behavioral guarantees, refusals, `CONTEXT.md` non-goals    |
| `docs/*.md` (rare)    | Non-code context   | Runbooks, immutable ADRs, or product/vision strategy only         |

Link to `claims/`, `--help`, `go doc`/`pkg.go.dev`, `skills/*/SKILL.md`, or `mise.toml` instead of duplicating flags, contracts, or tasks, and keep CLI `--help` and error strings compliant with [humanize](../../humanize/SKILL.md) (no repeated global qualifiers or middot-chained boilerplate examples).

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
1. **`## AI Agents` (optional)**: Include on repos with a consumer agent surface (skill, plugin, CLI, MCP, SDK, or `claims/`), omitting it on pure config or infra repos. Cap at 3 to 5 lines linking `gh skill install`, `plugin.json`, `--help`/`schema`/`mcp stdio`, `claims/README.md` (`claims/json/`), `go doc`/`pkg.go.dev`, and contributor `AGENTS.md`.
1. **`## Security`**: Link `https://github.com/<owner>/<repo>/security/policy` on public repos (omit on private repos without `SECURITY.md`).
1. **`## License`**: Link `[MIT](LICENSE)` (or the repo license) with copyright line.

Skip hype, `"Try it in 30 seconds"`, and `foo/bar` examples. Separate sentences with blank lines (`dprint` merges adjacent lines), keeping paragraphs under ~100 visible chars and list items under ~92 visible chars on GitHub.

### Badges by repo type

| Repo type                        | Recommended badges (3 to 5 max)                  | Notes                                             |
| :------------------------------- | :----------------------------------------------- | :------------------------------------------------ |
| **Private / Lean**               | None, or `CI` if Actions runs                    | Skip third-party shields.io badges                |
| **Go library or CLI + library**  | `CI`, `Go Reference`, `Release`, `Go`, `License` | Drop `Go Reference` without public API            |
| **Python package**               | `CI`, `PyPI`, `Python`, `License` (opt. `Docs`)  | Add `PyPI`/`Python` only after publish            |
| **Dotfiles / standalone binary** | `CI`, `Release`, `License`                       | Skip runtime badges listed in prerequisites       |
| **Web app / service**            | `CI`, `Release` (if tagged), `License` (public)  | Derive compatibility badges from checked metadata |

## Rare sidecar docs (`docs/*.md`)

Do not create `docs/install.md`, `docs/configuration.md`, or `docs/architecture.md` by default when `README.md`, `doc.go`, `--help`, schemas, and `claims/` (`claims/diagrams/`) already cover them. Add only files that code cannot own, linking siblings with relative `.md` paths and avoiding Zensical-only syntax:

- **`docs/operations.md` (or `docs/runbooks/<service>.md`)**: Day-2 upgrades, cutovers, backups, and troubleshooting per [adr-rfc](adr-rfc.md) / [runbook-postmortem](runbook-postmortem.md).
- **`docs/decisions/NNNN-<slug>.md`**: Immutable ADRs per [adr-rfc](adr-rfc.md).
- **`docs/vision.md` / `docs/product.md`**: Product strategy or market context that belongs outside code.

### Architecture doc diagrams

Prefer generated `claims/diagrams/` from `go-claims` or `pytest-claims` over hand-authored `docs/architecture.md`. Only when a multi-service or infra repo earns a separate `docs/architecture.md`, use C4 as a zoom-level mental model (never Mermaid experimental `C4Context` syntax) and cap it at 3 plain Mermaid diagrams per [mermaid](../../diagrams-as-code/references/mermaid.md):

| View               | Role          | Diagram type                    | When to include                                                              |
| :----------------- | :------------ | :------------------------------ | :--------------------------------------------------------------------------- |
| **System context** | C1 Context    | `flowchart LR`                  | Always: callers, system boundary, untrusted externals, and dashed edges      |
| **Containers**     | C2 Containers | `flowchart LR`                  | Multi-service or infra repos only (skip on single binaries or libraries)     |
| **Runtime flows**  | Dynamic view  | `sequenceDiagram` / `flowchart` | Always: 1 to 2 core request, pipeline, or protocol paths with failure tiers  |
| **Package layers** | C3 Components | `flowchart TB`                  | Single binaries or layered services, drift-checked from real package imports |

- **Pair with `claims/` and validate locally**: Map components to `claims/*.md` modules and run `mermaid render --format svg --warnings` locally instead of adding Node to Go or Python CI.

## AGENTS.md guidance

Split global persona (personal defaults), project `AGENTS.md` (repo invariants), and skills (reusable procedures). Lead rules with `**<2-6 word rule>**: <detail>`.

### Global persona

- **Ground in real corrections**: Derive rules from explicit user requests and repeated corrections, never transcript dumps.
- **Keep cross-cutting standards**: Hold communication, autonomy, security, taste, and done criteria globally while leaving tool manuals in skills.
- **Dry-run scenarios**: Verify dirty-tree fixes, read-only reviews, authorized releases, blocked gates, and stop requests each yield one clear action.

### Project `AGENTS.md`

Keep one shared `AGENTS.md` at 50 lines max within the local token budget in [daily-workflows](../../workstation/references/daily-workflows.md#context-budgets), never duplicated into host files or referencing workstation-only `dot` commands.

Keep principles high-level (always), stay concrete on commands, layout, and optional infra, and push technical contracts into executable claims (`go-claims` for Go, `pytest-claims` for Python) and `claims/CONTEXT.md`:

1. **Intro (2 sentences)**: Two single-sentence paragraphs stating what the project does and its vision or scope boundary.
1. **`## Principles`**: Always keep flat bold-led bullets at principle level for durable product, architecture, UX, safety, and authority stances (optional `###` only under 50 lines, with no versions, symbols, env vars, infra paths, or test-enforced mechanics), pushing technical contracts into `claims/` and referencing tenet trade-offs per [balancing](../../subagent/references/balancing.md).
1. **`## Commands`**: Stay concrete with verified safe local `mise` tasks, exact focused test commands, and a 1-line pre-release checklist on standard Go, GoReleaser, or PyPI repos, routing only bespoke multi-step deploys or releases to `.agents/skills/`.
1. **`## Layout`**: Stay concrete on entry points, directories, ownership, and test or privacy boundaries, pointing readers first to `claims/` (`go-claims` or `pytest-claims`), `README.md`, `SECURITY.md`, `docs/`, `docs/decisions/`, and `.agents/skills/` (group more than 8 repo skills under one collection skill).
1. **`## Infra` (optional)**: Add at the bottom when a repo owns cloud or deployment infrastructure, holding concrete technical items (owned stack, remote state, cross-repo boundaries, and deploy or cutover skill links) without polluting `## Principles`.
1. **`## Gotchas` (optional)**: Add at the bottom only for sharp repo-specific footguns that do not fit as principles, and delete copied global rules or dead tasks.

## Gotchas

- **Regenerate, never hand-edit**: Regenerate generated docs instead of patching outputs, preserving public anchors and excluding secrets or session state.
- **Portable Markdown**: Use `1.` lists, tagged fences, relative or `~`-relative paths, and doc URL comments below any config schema directive.
- **Guard `$` tokens**: Wrap `$` tokens in inline code or split lines because `dprint-plugin-markdown` parses two bare `$` chars on one line as inline LaTeX math and mangles adjacent backticks.
- **Audit backticks**: Check instruction docs for escaped, unmatched, or adjacent backticks after formatting.
