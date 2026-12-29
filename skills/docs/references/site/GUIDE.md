---
name: site
description: "Build Zensical docs, courses, and API sites, deploy Pages, or migrate MkDocs/Hugo."
---

# Documentation Sites

Opt-in Zensical setup after the [3-stage ladder](../../SKILL.md#routing) earns a hosted site, Python `mkdocstrings` API docs, standalone docs, or a course.

See [configuration](configuration.md) for theme flags, plugins, and Zensical Markdown, and [migration](migration.md) for MkDocs or Hugo moves.

## Workflow

### 1. Add dependencies and starter config

- Check [Zensical releases](https://github.com/zensical/zensical/releases) and add `zensical`, plus `mkdocstrings-python` for Python library API docs.
- Copy [zensical.toml](templates/zensical.toml) and [index.md](templates/index.md) (to `docs/index.md`), filling placeholders and setting `site_url`.
- Uncomment `mkdocstrings` and `api-autonav` for library API docs per [configuration](configuration.md).

```bash
UV_MALWARE_CHECK=1 uv add --dev zensical
```

### 2. Author lean progressive pages

- Keep `README.md` to a 1-page pitch, smoke command, and link to Getting Started so install guides never duplicate.
- Start with 3 to 5 pages (Home, Getting Started, Reference, adding Guides or Upgrades only when earned) and avoid empty Diataxis folders.
- For courses or workshops, split a zero-terminal Visual Path from an Engineer Path and copy [lesson.md](templates/lesson.md).

### 3. Wire tasks, ignores, and strict builds

- Add `build` and `serve` from [mise.toml](templates/mise.toml) (suffix `:docs` if `build` already exists).
- Add `site/`, `.cache/`, and `.venv/` to `.gitignore`.
- [betterleaks.toml](../../../code-security/templates/betterleaks.toml) skips `.venv/` while never skipping `.cache/` or `.env*`.
- Confirm strict builds exit 0.

```bash
uv run --locked zensical build --clean --strict
```

### 4. Publish Pages

- Versioned repos with `cd.yml` publish Pages on `v*` tags per [cd](../../../github/references/ci-cd/cd.md#github-pages-pipeline) so CI stays read-only.
- Standalone doc sites or courses publish from `main` via [docs.yml](templates/docs.yml).

## Standalone Sites & Courses

- Bootstrap repo files per [github/bootstrap](../../../github/references/bootstrap.md), then run `uv init --bare <slug>`.
- Set `package = false`, `preview-features = ["audit-command", "malware-check"]`, and `exclude-newer = "2d"` under `[tool.uv]` before adding `zensical`.
- Copy [mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml), [typos.toml](templates/typos.toml) (`.typos.toml`), and [docs.yml](templates/docs.yml).
- Copy [dprint.jsonc](../../../mise/templates/dprint.jsonc) adding `"list.indentKind": "pythonMarkdown"` under `markdown`, and align `.python-version` with `mise.toml`.
- Copy [betterleaks.toml](../../../code-security/templates/betterleaks.toml) as `.betterleaks.toml`, and optional [abbreviations.md](templates/abbreviations.md) to `includes/abbreviations.md`.
- Serve locally, inspect desktop and `390x844` renders via [playwright](../../../web-frontend/references/playwright.md) or [chrome-devtools](../../../web-frontend/references/chrome-devtools.md), and run Vale ([humanize](../../../humanize/SKILL.md#align--pre-send-gate)) plus `lychee`.

```bash
uv run --locked zensical serve -a 127.0.0.1:${PORT:-8000}
```

## Gotchas

- **Read errors from the top**: Strict builds print `file:line:col` before tracebacks and emit ANSI even when piped.
- **Strict mode skips Markdown syntax**: Unclosed fences and unknown icons build silently, so inspect rendered pages directly.
- **Set `site_url` accurately**: `llmstxt` aborts without it, and wrong prefixes break sitemaps and instant nav.
- **Pre-1.0 limits**: Zensical silently drops unsupported MkDocs Python plugins, rejects `docs_dir = "."`, breaks on uv symlinks, and lacks `serve --strict`.
- **Optional Fmind theme**: `~/.agents/themes/zensical/fmind.css` adds light tokens and `[data-md-color-scheme="slate"]` Mermaid dark-mode overrides.
- Set Google Sans and Google Sans Code under `[project.theme.font]`, keeping customer branding on client sites.
