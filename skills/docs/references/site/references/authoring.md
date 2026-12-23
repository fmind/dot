# Authoring

Page structure and syntax beyond standard Markdown, pairing [Zensical authoring](https://zensical.org/docs/authoring/markdown/) with [humanize visuals](../../../../humanize/references/primitives.md#channel-primitives).

## Progressive Information Architecture

Organize documentation around the reader's natural progression, not rigid 4-quadrant Diataxis folders.

- **Home (`index.md`)**: Write a 2-sentence purpose, minimal install with first verified command, and short next-step links in about 25 lines without 4-card filler walls.
- **Getting Started**: Add optional `install.md` if not on Home, `setup.md`, and one end-to-end verified `quickstart.md`.
- **Guides (only as needed)**: Add focused task pages such as `configuration.md`, integrations, or deployment.
- **Reference**: Keep concise `cli.md` or `config.md`, auto-generated API Reference, and `glossary.md` when domain terms warrant it.
- **Upgrades (only when breaking changes ship)**: Track versioned migration notes in `upgrades.md`.

### Keep sites lean

- **Target 3 to 5 pages once a site is earned**: Keep simple repos on `README.md` or plain `docs/*.md`. When a hosted site is justified, start with Home, Getting Started, and Reference.
- **Avoid filler folders**: Never invent thin `Tutorials/` or `Concepts/` directories, bury required setup inside reference tables, or interrupt procedures with essays.

## Page Hygiene

- **Consistent pages**: Use one H1, stable headings, and frontmatter `description` on every page for search snippets, social cards, and `llms.txt`.
- **Source `.md` links**: Link `../guides/configuration.md#env` rather than built URLs so `--strict` checks targets and anchors, escaping literal brackets as `\[`.
- **Redirect moves immediately**: Add `redirects` mappings whenever a published page or heading moves.

## Zensical Markdown

Keep 4-space indentation inside admonition, tab, and annotation bodies per [primitives](../../../../humanize/references/primitives.md#channel-primitives), and never emit GitHub-only `> [!IMPORTANT]` blocks.

- **Callouts and tabs**: Use `!!! note|tip|warning|danger` or collapsible `???` admonitions for takeaways and `=== "Tab"` for alternatives, matching [dprint](../../../../mise/references/dprint.md#gotchas) list indentation.
- **Include tested source**: Pull snippets via `--8<-- "src/pkg/module.py"` or `--8<-- "file.py:name"` with `[start:name]` and `[end:name]`, letting `check_paths` fail strict builds on missing files.
- **Diagrams**: [zensical.toml](../templates/zensical.toml) enables [Mermaid](../../../../diagrams-as-code/references/mermaid/GUIDE.md) superfences and mirrors `unpkg.com/mermaid@*` via `privacy.assets_include` by default. Zensical themes 5 classic diagram types (`flowchart`, `sequenceDiagram`, `classDiagram`, `stateDiagram-v2`, `erDiagram`) for dark mode and lacks native zoom, so keep diagrams compact, preview with `zensical serve` (not `live-preview.nvim` 11.3.0), and validate diagrams manually via `mermaid render`. Commit [Typst](../../../../diagrams-as-code/references/typst.md) or [SVG](../../../../diagrams-as-code/references/svg/GUIDE.md) assets in `docs/assets/` for branded or v13-only visuals.
- **Glossary tooltips**: Create optional `includes/abbreviations.md` with blank-line-separated `*[CLI]: Command-Line Interface` entries and enable `snippets.auto_append`.
- **Page frontmatter**: Use `hide: [navigation, toc, footer]`, `icon: lucide/rocket`, `status: new`, or `search: {exclude: true}` per page as needed.

## Courses & Workshops (Opt-In)

- **Role-split and cadence**: Separate a zero-terminal Visual Path from the Engineer Path, offer a skippable Lesson 0, and give core lessons a diagram, clickable scenario quizzes, and a share-back takeaway.
- **Cheat sheet and live paths**: Push deep reference to a Cheat Sheet and verify every referenced path against the live starter repo.

## Content Practices

- **Copyable commands**: Put copyable commands in `bash` or `sh` fences without `$ ` prompts, place expected output in a separate `text` block, and include tested code via `--8<--`.
- **No untrusted build execution**: Test examples in separate bounded tasks and enable `markdown-exec` only on trusted repos.
- **Curate `llms.txt` when noisy**: Narrow `sections` if archives bloat it, noting unlisted pages lose Copy as Markdown.
- **Verify builds and API docs**: Follow [site](../GUIDE.md) for strict builds, `lychee` link checks, and `mkdocstrings` plus `api-autonav` setup instead of `pdoc`.
