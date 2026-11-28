# Authoring

Page structure and syntax beyond standard Markdown ([Zensical authoring](https://zensical.org/docs/authoring/markdown/) and [humanize visuals](../../../../humanize/references/primitives.md#channel-primitives)).

## Progressive Information Architecture

Organize documentation around the reader's natural progression (like `openspec.dev/docs/`), not rigid 4-quadrant Diataxis folders:

- **Home (`index.md`)**: 2-sentence purpose, minimal install + first verified command, and short next-step links (`~25` lines; avoid 4-card filler walls).
- **Getting Started**: `install.md` (optional if covered on Home), `setup.md`, and `quickstart.md` (one end-to-end verified path).
- **Guides** _(only as needed)_: focused task/workflow pages (`configuration.md`, integrations, deployment).
- **Reference**: concise `cli.md` or `config.md`, auto-generated `API Reference` (`mkdocstrings` + `api-autonav` for Python libraries), and `glossary.md` when domain terms warrant it.
- **Upgrades** _(only when breaking changes ship)_: versioned migration notes (`upgrades.md`).

Omit empty sections: a small Python CLI, library, agent, or data package needs only `3`–`5` crisp pages (`Home`, `Getting Started`, `Reference`). Never invent thin `Tutorials/` or `Concepts/` filler directories, and keep pages focused (do not bury required setup inside reference tables or interrupt step-by-step procedures with multi-paragraph essays).

## Page Hygiene

- **Consistent pages**: one H1, stable headings, and frontmatter `description` on every page (reused by search snippets, social cards, and `llms.txt`).
- **Source `.md` links**: link `../guides/configuration.md#env`, never built URLs, so `--strict` checks targets and anchors; escape literal brackets as `\[`.
- **Redirect moves immediately**: add `redirects` mappings whenever a published page or heading moves.

## Zensical Markdown

Keep 4-space indentation inside admonition, tab, and annotation bodies ([primitives](../../../../humanize/references/primitives.md#channel-primitives)); never emit GitHub-only `> [!IMPORTANT]` blocks in Zensical docs:

- **Callouts & tabs**: use `!!! note|tip|warning|danger` or collapsible `???` admonitions for takeaways and `=== "Tab"` for alternatives (configure Zensical list indentation in [dprint](../../../../mise/references/dprint.md#gotchas)).
- **Include tested source**: `--8<-- "src/pkg/module.py"` or `--8<-- "file.py:name"` (`# --8<-- [start:name]` .. `[end:name]`); `check_paths` fails strict builds on missing files.
- **Diagrams**: enable opt-in `mermaid` superfences in `zensical.toml` (with `unpkg.com/mermaid@*` in `privacy.assets_include`), or commit [Typst](../../../../diagrams-as-code/references/typst.md) / [D2](../../../../diagrams-as-code/references/d2.md) / [SVG](../../../../diagrams-as-code/references/svg/GUIDE.md) assets in `docs/assets/`.
- **Glossary & frontmatter**: optional `includes/abbreviations.md` (`*[CLI]: Command-Line Interface`, separated by blank lines) via `snippets.auto_append`; frontmatter supports `hide: [navigation, toc, footer]`, `icon: lucide/rocket`, `status: new`, `search: {exclude: true}`.

## Courses & Workshops (Opt-In)

- **Role-split & cadence**: separate a zero-terminal Visual Path from the Engineer Path, offer a skippable Lesson 0, and give core lessons a diagram, clickable scenario quizzes (`- [ ]` + collapsible `??? question`), and a concrete share-back takeaway; push deep reference to a Cheat Sheet and verify every referenced path against the live starter repo.

## Content Practices

- **Copyable commands & verified links**: put copyable commands in `bash`/`sh` fences without `$ ` prompts, place expected output in a separate `text` block (matching `README.md`), include tested code via `--8<--`, check internal links with `zensical build --clean --strict`, and check external URLs with `lychee --no-progress --include-fragments=full docs/`.
- **No untrusted build execution**: test examples in separate bounded tasks; enable `markdown-exec` only on trusted repos.
- **API docs via Zensical**: uncomment `mkdocstrings` + `api-autonav` in [zensical.toml](../templates/zensical.toml), never `pdoc`.
- **Curate `llms.txt` when noisy**: narrow `sections` if archives bloat it, noting unlisted pages lose Copy as Markdown.
