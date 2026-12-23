---
name: repository
description: "Sync README, AGENTS.md, repo docs with verified behavior."
---

# Repository Documentation

Keep human and agent docs aligned with live code, with one canonical owner per claim.

## Documentation Ladder

- **Stage 1 (`README.md` only)**: Default for simple projects, small CLIs (`--help` owns flags), Go libraries (`pkg.go.dev` owns API docs), and private repos.
- **Stage 2 (`README.md` + plain `docs/*.md`)**: Default growth path for Go repos and medium projects once `README.md` exceeds ~250 lines. Keep flat operational files (`install.md`, `configuration.md`, `architecture.md`, `operations.md`, `decisions/`) in GitHub-flavored Markdown with native Mermaid per [plain docs guidance](references/docs.md) and zero build chain.
- **Stage 3 (Opt-in Zensical site)**: Reserve [site](../site/GUIDE.md) for flagship multi-page products, Python libraries wanting `mkdocstrings` API docs, standalone doc sites, or courses. Discourage by default on Go repos to avoid adding a Python/`uv` toolchain.

## Workflow

### 1. Inventory documentation surfaces

- Locate `README.md`, root and nested `AGENTS.md`, `docs/`, `.github/*.md`, generated help, and `.agents/skills/*/SKILL.md` plus any repo skill catalog.

### 2. Verify claims against live code

- Check entry points, source, tests, manifests, mise tasks, hooks, CI, and `--help` output for every documented path, flag, version, and example.

### 3. Route edits by audience

- Apply [humanize](../../../humanize/SKILL.md) and [README guidance](references/readme.md) for scannable human docs, badges, assets, and policy links.
- Apply [plain docs guidance](references/docs.md) for Stage 2 operational `docs/*.md` pages, four-way ownership boundaries, and architecture diagrams.
- Apply [AGENTS guidance](references/agents.md) for concise, literal agent rules and layout, moving reusable procedures into skills.

### 4. Gate and verify

- Run repo doc checks, Vale on external user-facing docs, typos, `dot context --check` after instruction or skill edits, `dprint check`, manual `mermaid render` when diagrams change, and any site build.
- Verify links and fragments with lychee (add `--include-fragments=full` and `--include-verbatim` when code-block URLs carry claims), inspect rendered visuals, and apply risk-gated review per [subagent](../../../subagent/SKILL.md) on substantive rewrites.

```bash
dot context --check
dprint check
lychee --no-progress --include-fragments=full <files>
# when diagrams change:
mermaid render --format svg --warnings >/dev/null < diagram.mmd
```

### 5. Report verification

- Report changed files, concrete verification evidence, and any unverified external claims.

## Gotchas

### Ownership and hygiene

- **Regenerate, never hand-edit**: Regenerate generated docs instead of patching outputs, and report local checks, CI, deploy, and publication statuses separately.
- **Preserve anchors and hygiene**: Preserve public anchors and exclude secrets or session state.

### Markdown syntax

- **Portable Markdown defaults**: Use `1.` ordered lists, language-tagged fences, one short sentence per line fitting the viewport width (soft preference, not a hard blocker), relative or `~`-relative paths in skills and `AGENTS.md`, and official docs URL comments atop configs below any schema directive.
- **Guard `$` tokens**: `dprint-plugin-markdown` parses two bare `$` characters on one line as inline LaTeX math and mangles adjacent backticks and spaces.
- **Code-span `$` and audit backticks**: Wrap `$` tokens in inline code or split lines, and check instruction docs for escaped, unmatched, or adjacent backticks.

## Documentation

### Standards

- [GitHub README guidance](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes)
- [AGENTS.md](https://agents.md)
- [Agent Skills](https://agentskills.io/specification)

### Companion skills

- [project-setup](../../../agent-harnesses/references/project-setup.md)
- [humanize](../../../humanize/SKILL.md)
- [skillify](../../../skillify/SKILL.md)
- [dprint](../../../mise/references/dprint.md)
- [diagrams-as-code](../../../diagrams-as-code/SKILL.md)
