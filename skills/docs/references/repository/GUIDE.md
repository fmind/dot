---
name: repository
description: "Sync README, AGENTS.md, and plain repo docs with verified behavior."
---

# Repository Documentation

Keep human and agent docs aligned with live code, with one canonical owner per claim.

Use [docs.md](docs.md) for ownership boundaries, README structure, and Stage 2 plain `docs/*.md` pages.

## Documentation Ladder

- **Stage 1 (`README.md` only)**: Default for simple projects, small CLIs (`--help` owns flags), Go libraries (`pkg.go.dev` owns APIs), and private repos.
- **Stage 2 (`README.md` + plain `docs/*.md`)**: Default past ~250 lines using flat GitHub-flavored Markdown with native Mermaid ([docs.md](docs.md)).
- **Stage 3 (Opt-in Zensical site)**: Reserve [site](../site.md) for flagship multi-page sites or Python `mkdocstrings` APIs. Avoid Python/`uv` in Go repos solely for docs.

## Workflow

1. **Inventory surfaces**: Check `README.md`, root and nested `AGENTS.md`, `docs/`, `.github/*.md`, `--help`, and `.agents/skills/*/SKILL.md`.
1. **Verify live behavior**: Cross-check entry points, source, tests, manifests, `mise` tasks, hooks, CI, and `--help` for every path, flag, and example.
1. **Route edits**: Use [humanize](../../../humanize/SKILL.md) and [docs.md](docs.md) for human docs, and the `AGENTS.md` schema below for agent instructions.
1. **Gate and verify**: Run Vale, typos, `dot context --check`, `dprint check`, `lychee`, and `mermaid render`.
1. Request [subagent](../../../subagent/SKILL.md) review on major rewrites.
1. **Report honestly**: Separate local checks, CI, deploy, and publication status, noting any unverified external claims.

```bash
dot context --check
dprint check
lychee --no-progress --include-fragments=full <files>
mermaid render --format svg --warnings >/dev/null < diagram.mmd
```

## AGENTS.md Guidance

Split global persona (personal defaults), project `AGENTS.md` (repo invariants), and skills (reusable procedures).

Lead rules with `**<2-6 word rule>**: <detail>`.

### Global persona

- **Ground in real corrections**: Derive rules from explicit user requests and repeated corrections, never transcript dumps.
- **Keep cross-cutting standards**: Hold communication, autonomy, security, taste, and done criteria globally while leaving tool manuals in skills.
- **Dry-run scenarios**: Verify dirty-tree fixes, read-only reviews, authorized releases, blocked gates, and stop requests each yield one clear action.

### Project `AGENTS.md`

Keep one shared `AGENTS.md` at 50 lines max within the local token budget in [context](../../../dot-cli/references/context.md#budget-limits--rules), never duplicated into host files or referencing workstation-only `dot` commands:

1. **Intro (2 sentences)**: Two single-sentence paragraphs stating what the project does and its vision or scope boundary.
1. **`## Principles`**: Flat bold-led bullets by default for durable architecture, UX, safety, and authority invariants (optional `###` only under 50 lines, no versions or symbols). Reference tenet trade-offs per [balancing](../../../subagent/references/balancing.md).
1. **`## Commands`**: Verified safe local `mise` tasks and focused test commands, routing multi-step deploys and releases to `.agents/skills/`.
1. **`## Layout`**: Route directories, test and privacy boundaries, `README.md`, `SECURITY.md`, `docs/`, `docs/decisions/`, `claims/`, and `.agents/skills/`.
   - Group more than 8 repo skills under one collection skill.
1. **`## Gotchas` (optional)**: Add after `## Layout` only for sharp repo-specific footguns that do not fit as principles, and delete copied global rules or dead tasks.

## Gotchas

- **Regenerate, never hand-edit**: Regenerate generated docs instead of patching outputs, preserving public anchors and excluding secrets or session state.
- **Portable Markdown**: Use `1.` lists, tagged fences, relative or `~`-relative paths, and doc URL comments below any config schema directive.
- **Guard `$` tokens**: `dprint-plugin-markdown` parses two bare `$` chars on one line as inline LaTeX math and mangles adjacent backticks and spaces.
- Wrap `$` tokens in inline code or split lines, and audit instruction docs for escaped, unmatched, or adjacent backticks.
