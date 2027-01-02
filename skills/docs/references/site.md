---
name: site
description: "Build Zensical docs and Python API sites and deploy GitHub Pages."
---

# Documentation Sites

Opt-in Zensical setup after the [code-first routing](../SKILL.md#routing) earns a hosted site, Python `mkdocstrings` API docs, or standalone docs ([supported plugins](https://zensical.org/docs/compatibility/mkdocs/plugins/)).

## Workflow

### 1. Bootstrap site config and dependencies

- Bootstrap repo files per [github/bootstrap](../../github/references/bootstrap.md), or run `uv init --bare <slug>` (`package = false` under `[tool.uv]`) for standalone sites.
- Copy [zensical.toml](../templates/site/zensical.toml) and layer `python`, `uv`, `typos`, plus `build`/`serve` tasks onto [repo-core.toml](../../mise/templates/repo-core.toml) (or suffix `build:docs`/`serve:docs` inside an existing app repo).
- Add [typos.toml](../../mise/templates/typos.toml) (`.typos.toml`) and [dprint.jsonc.template](../../mise/templates/dprint.jsonc.template) setting both `"list.indentKind": "pythonMarkdown"` and `"pythonMarkdown.blocks": true` under `"markdown"` (without `pythonMarkdown.blocks`, `dprint fmt` collapses `!!!` admonitions and `=== "Tab"` blocks).
- Add [betterleaks.toml](../../code-security/templates/betterleaks.toml) and [docs.yml](../templates/site/docs.yml) (pin SHAs via `arbitre update --apply`).
- Add `zensical` (plus `mkdocstrings-python` for Python API docs), ignoring `site/`, `.cache/`, and `.venv/`.

```bash
UV_MALWARE_CHECK=1 uv add --dev zensical
uv run --locked zensical build --clean --strict
uv run --locked zensical serve -a 127.0.0.1:${PORT:-8000}
```

### 2. Author lean progressive pages

- Keep `README.md` to a 1-page pitch, smoke command, and link to Getting Started so install guides never duplicate.
- Start with 3 to 5 pages (Home, Getting Started, Reference, adding Guides only when earned) with one H1 and `description` frontmatter per page.
- Indent `!!!`/`???` admonitions and `=== "Tab"` bodies by 4 spaces, never GitHub `> [!IMPORTANT]`.
- Include tested code snippets via `--8<-- "src/pkg/module.py"` with `check_paths = true`.

### 3. Verify and publish

- Run global `vale --output=line` locally on touched docs per [humanize](../../humanize/SKILL.md#align--pre-send-gate) without copying `.vale/styles/Fmind/` into repos.
- Inspect desktop and `390x844` renders via [playwright](../../web-frontend/references/playwright.md), run `mise run check && mise run build`, and enable GitHub Pages (`Source: GitHub Actions`).

## Gotchas

- **Read errors from the top**: Strict builds print `file:line:col` before tracebacks.
- **Silent skips**: Inspect rendered pages directly because builds skip unclosed fences and unknown icons silently.
- **Set `site_url` accurately**: `llmstxt` aborts without it, and drop `navigation.instant` for offline builds.
- **Theme feature conflicts**: `navigation.indexes` conflicts with `toc.integrate`, and `navigation.prune` conflicts with `navigation.expand`.
- **Copy action**: `content.action.copy` renders only on pages matched by `llmstxt.sections`.
- **Fonts and custom JS**: Override `--md-text-font` or `--md-code-font` (never `font-family`) and wrap custom JS re-init in `document$.subscribe(...)`.
- **Exec plugin**: Enable `markdown-exec` only on trusted repos.
- **Branding**: [zensical.toml](../templates/site/zensical.toml) pairs cleanly with optional `themes/zensical/fmind.css` synced via `theme sync` and gated by `theme check` (swap fonts and palette for client sites).
