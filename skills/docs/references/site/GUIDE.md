---
name: site
description: "Build Zensical docs, courses, and API sites, deploy Pages, or migrate MkDocs/Hugo."
---

# Documentation Sites

Use Zensical by default for Python project docs, standalone sites, and courses, keeping an existing generator only when required or requested.

[docs/repository](../repository/GUIDE.md) owns README and `AGENTS.md` sync, while [humanize](../../../humanize/SKILL.md) and [authoring](references/authoring.md) own prose and progressive site structure.

## Workflow (Project Docs Default)

### 1. Add dev dependencies

- Check the [latest Zensical release](https://github.com/zensical/zensical/releases) and add Zensical (plus `mkdocstrings-python` for library API docs) without duplicating repo tooling.

```bash
UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'zensical>=0.1.7,<0.2'
```

### 2. Apply the unified starter

- Copy [zensical.toml](templates/zensical.toml) and [index.md](templates/index.md) (`docs/index.md`), fill placeholders, and set `site_url`.
- Uncomment `mkdocstrings` and `api-autonav` for library API reference ([configuration](references/configuration.md)).

### 3. Write progressive pages under `docs/`

- Follow [authoring](references/authoring.md) (`Home -> Getting Started -> Guides -> Reference -> Upgrades`), omitting empty sections so small tools stay at `3` to `5` concise pages.
- Keep `README.md` to a 1-page value pitch, smoke command, and link to `Getting Started` so install guides do not duplicate.

### 4. Wire tasks and verify locally

- Add `build:docs` and `serve:docs` from [mise.toml](templates/mise.toml) to the repo's existing `mise.toml` (never replace Python's `mise.toml`), and ignore `site/` and `.cache/`.
- Confirm strict builds exit `0`.

```bash
uv run --locked zensical build --clean --strict
```

### 5. Publish Pages and optional portals

- Versioned repos with `cd.yml` publish Pages on `v*` tags via [github/ci-cd](../../../github/references/ci-cd/references/cd.md#github-pages-pipeline) so live docs match the latest release and CI stays read-only.
- Standalone doc sites or repos without `cd.yml` copy pinned [docs.yml](templates/docs.yml) on `main` (enabling Pages or deploying requires publication authority).
- Mount opt-in [LikeC4](../../../diagrams-as-code/references/likec4.md) HTML portals under `site/` after `zensical build --clean --strict` per [mounted portals](references/configuration.md#mounted-portals).

## Standalone Sites, Courses, and Migration (Opt-In)

### Migration and standalone setup

- **Existing MkDocs or Hugo**: Preserve content, URLs, and publishing rules via [migration](references/migration.md).
- **Standalone docs repo**: Follow [github/bootstrap](../../../github/references/bootstrap.md) for the shared repo layer (`LICENSE`, `AGENTS.md`, `security.yml`, `arbitre.yaml`, `dependabot.yml`), run `uv init --bare <slug>`, add `[tool.uv]` config (`package = false`) plus `zensical`, ignore `site/`, `.cache/`, and `.venv/` in `.gitignore` (keeps lychee and typos clean; `.betterleaks.toml` prefilter handles `betterleaks`), and copy [mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml), [dprint.jsonc](../../../mise/templates/dprint.jsonc), [typos.toml](templates/typos.toml) (`.typos.toml`), [betterleaks.toml](../../../code-security/templates/betterleaks.toml) (`.betterleaks.toml`), `.python-version`, and [docs.yml](templates/docs.yml).

### Branding, courses, and verification

- **Branding, glossary, and courses**: Optionally copy `~/.agents/themes/zensical/fmind.css` (`docs/stylesheets/fmind.css`), [abbreviations.md](templates/abbreviations.md) (`includes/abbreviations.md`), or [lesson.md](templates/lesson.md) for interactive workshops.
- **Visual and prose verification**: For public launches or visual changes, serve locally, inspect desktop and `390x844` renders ([playwright](../../../web-frontend/references/playwright.md), [chrome-devtools](../../../web-frontend/references/chrome-devtools.md)), and run Vale ([humanize](../../../humanize/SKILL.md#pre-send-gate)) plus lychee.

```bash
uv run --locked zensical serve -a 127.0.0.1:${PORT:-8000}
vale --no-global --config ~/.config/vale/.vale.ini docs/
```

## Gotchas

### Build diagnostics

- **Read errors from the top**: Strict builds print `file:line:col` before tracebacks and emit ANSI even when piped (`perl -pe 's/\e\[[0-9;]*m//g'`).
- **Strict mode checks targets, not Markdown syntax**: Unclosed fences and unknown icons build silently, so inspect rendered pages directly.

### Configuration and branding

- **Set `site_url` accurately** ([configuration](references/configuration.md)): `llmstxt` aborts without it, and wrong prefixes break sitemaps and instant nav.
- **Pre-1.0 limits** ([native plugins](references/configuration.md#native-plugins)): `0.1.x` drops unsupported MkDocs Python plugins (`gen-files`, `hooks`) silently, `docs_dir` cannot be `.`, uv symlinks fail, and `serve` lacks `--strict`.
- **Optional Fmind theme**: Optional `fmind.css` uses `~/.agents/DESIGN.md` tokens and Google Sans.
- **Keep site branding**: Preserve existing or customer branding and generate Fmind visuals via [diagrams-as-code](../../../diagrams-as-code/SKILL.md).

## Documentation

- [Get started](https://zensical.org/docs/get-started/)
- [Configuration](https://zensical.org/docs/setup/basics/)
- [Plugins](https://zensical.org/docs/compatibility/mkdocs/plugins/)
- [Publishing](https://zensical.org/docs/publish-your-site/)
- [zensical/zensical](https://github.com/zensical/zensical) ([releases](https://github.com/zensical/zensical/releases))
- [Zensical Studio](https://zensical.org/studio) (VS Code preview and lint)
