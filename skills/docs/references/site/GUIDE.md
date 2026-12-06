---
name: site
description: "Build Zensical docs, courses, and API sites, deploy Pages, or migrate MkDocs/Hugo."
---

# Documentation Sites

Use Zensical by default for Python project docs, standalone sites, and courses, and keep an existing generator only when required or requested. [docs/repository](../repository/GUIDE.md) owns README/AGENTS sync, while [humanize](../../../humanize/SKILL.md) and [authoring](references/authoring.md) own prose and progressive site structure.

## Project Docs (Default for Python Repos)

Add lean progressive docs directly to an existing Python repo without duplicating repo tooling:

1. **Add dev dependencies**: check the [latest release](https://github.com/zensical/zensical/releases) and add Zensical (plus `mkdocstrings-python` for library API docs):
   ```bash
   UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev 'zensical>=0.1.1,<0.2'
   ```
1. **Apply the unified starter**: copy [zensical.toml](templates/zensical.toml) and [index.md](templates/index.md) (`docs/index.md`), fill placeholders, set `site_url`, and uncomment `mkdocstrings` + `api-autonav` for library API reference (see [configuration](references/configuration.md)).
1. **Write progressive pages under `docs/`**: follow [authoring](references/authoring.md) (`Home -> Getting Started -> Guides -> Reference -> Upgrades`, omitting empty sections so small tools stay at `3`–`5` concise pages). Keep `README.md` to 1-page value + smoke command + link to `Getting Started` so install guides do not duplicate.
1. **Wire tasks & verify locally**: add `build:docs` and `serve:docs` from [mise.toml](templates/mise.toml) to the repo's existing `mise.toml` (never replace Python's `mise.toml`), ignore `site/` and `.cache/`, and verify `uv run --locked zensical build --clean --strict` exits `0`.
1. **Publish Pages & optional portals**:
   - Versioned repos with `cd.yml` publish Pages on `v*` tags via [github/ci-cd](../../../github/references/ci-cd/references/cd.md#github-pages-pipeline) so live docs match the latest release and CI stays read-only.
   - Standalone doc sites or repos without `cd.yml` copy pinned [docs.yml](templates/docs.yml) on `main` (enabling Pages or deploying requires publication authority).
   - To mount opt-in [LikeC4](../../../diagrams-as-code/references/likec4.md) or [Allure 3 acceptance](../../../python/references/testing/references/acceptance.md) HTML portals under `site/` after `zensical build --clean --strict`, see [mounted portals](references/configuration.md#mounted-portals).

## Standalone Sites, Courses, & Migration (Opt-In)

- **Existing MkDocs or Hugo**: preserve content, URLs, and publishing rules via [migration](references/migration.md).
- **Standalone docs repo**: follow [github/bootstrap](../../../github/references/bootstrap.md) for the shared repo layer (`LICENSE`, `AGENTS.md`, `security.yml`, `jactionlint.yaml`, `dependabot.yml`), then run `uv init --bare <slug>`, add `zensical`, ignore `site/`, `.cache/`, and `.venv/` in `.gitignore` (so strict builds never pollute `lychee`, `betterleaks`, or `typos`), and copy [mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml), [dprint.json](../../../mise/templates/dprint.json), `.betterleaks.toml` ([betterleaks.toml](../../../code-security/templates/betterleaks.toml)), `.python-version`, and [docs.yml](templates/docs.yml).
- **Branding, glossary, & courses**: optionally copy `~/.agents/themes/zensical/fmind.css` (`docs/stylesheets/fmind.css`), [abbreviations.md](templates/abbreviations.md) (`includes/abbreviations.md`), or [lesson.md](templates/lesson.md) for interactive workshops.
- **Visual & prose verification**: for public launches or visual changes, serve `uv run --locked zensical serve -a 127.0.0.1:${PORT:-8000}` and inspect desktop + `390x844` renders ([playwright](../../../web-frontend/references/playwright.md) / [chrome-devtools](../../../web-frontend/references/chrome-devtools.md)), run `vale --no-global --config ~/.config/vale/.vale.ini` ([humanize](../../../humanize/SKILL.md#pre-send-gate)), and run `lychee`.

## Gotchas

- **Read errors from the top**: strict builds print `file:line:col` before tracebacks and emit ANSI even when piped (`perl -pe 's/\e\[[0-9;]*m//g'`).
- **Strict mode checks targets, not Markdown syntax**: unclosed fences and unknown icons build silently. Inspect rendered pages.
- **Set `site_url` accurately** ([configuration](references/configuration.md)): `llmstxt` aborts without it and wrong prefixes break sitemaps and instant nav.
- **Pre-1.0 limits** ([native plugins](references/configuration.md#native-plugins)): `0.1.x` drops unsupported MkDocs Python plugins (`gen-files`, `hooks`) silently. `docs_dir` cannot be `.`, uv symlinks fail, and `serve` lacks `--strict`.
- **Keep site branding**: optional `fmind.css` uses `~/.agents/DESIGN.md` tokens and Google Sans. Preserve existing/customer branding and generate Fmind visuals via [diagrams-as-code](../../../diagrams-as-code/SKILL.md).

## Documentation

- [Get started](https://zensical.org/docs/get-started/) · [Configuration](https://zensical.org/docs/setup/basics/) · [Plugins](https://zensical.org/docs/compatibility/mkdocs/plugins/) · [Publishing](https://zensical.org/docs/publish-your-site/) · [zensical/zensical](https://github.com/zensical/zensical) ([releases](https://github.com/zensical/zensical/releases)) · [Zensical Studio](https://zensical.org/studio) (VS Code preview/lint).
