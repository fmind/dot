---
name: site
description: "Build Zensical docs, courses, and API sites, deploy Pages, or migrate MkDocs/Hugo."
---

# Documentation Sites

Use Zensical opt-in for flagship multi-page docs, Python libraries needing `mkdocstrings` API reference, standalone sites, and courses, keeping an existing generator only when requested.

Keep simple projects on `README.md` only and grow Go or medium repos with plain GitHub-rendered `docs/*.md` (plus `pkg.go.dev` for Go APIs), adding Zensical to a Go repo only when a flagship product explicitly needs a hosted site.

[docs/repository](../repository/GUIDE.md) owns README and `AGENTS.md` sync, and [authoring](references/authoring.md) owns progressive site structure.

## Workflow

### 1. Add dev dependencies

- Check the [latest Zensical release](https://github.com/zensical/zensical/releases) and add Zensical, plus `mkdocstrings-python` for library API docs.

```bash
uv add --dev zensical
```

### 2. Apply the unified starter

- Copy [zensical.toml](templates/zensical.toml) and [index.md](templates/index.md) to `docs/index.md`, fill placeholders, and set `site_url`.
- Uncomment `mkdocstrings` and `api-autonav` for library API docs per [configuration](references/configuration.md).

### 3. Write progressive pages under `docs/`

- Follow [authoring](references/authoring.md) so small tools stay at 3 to 5 concise pages.
- Keep `README.md` to a 1-page value pitch, smoke command, and link to Getting Started so install guides do not duplicate.

### 4. Wire tasks and verify locally

- Add `build` and `serve` from [mise.toml](templates/mise.toml) to the repo's existing `mise.toml`, or suffix `:docs` if `build` already exists.
- Add `site/`, `.cache/`, and `.venv/` to `.gitignore` so `lychee` and `typos` skip generated files, noting [betterleaks.toml](../../../code-security/templates/betterleaks.toml) only skips `.venv/` among those three and never skips `.cache/` or `.env*`.
- Confirm strict builds exit 0.

```bash
uv run --locked zensical build --clean --strict
```

### 5. Publish Pages and optional portals

- Versioned repos with `cd.yml` publish Pages on `v*` tags per [cd-deploy](../../../github/references/ci-cd/references/cd-deploy.md#github-pages-pipeline) so CI stays read-only.
- Standalone doc sites or courses follow [standalone](references/standalone.md), and existing MkDocs or Hugo sites follow [migration](references/migration.md).
- Mount opt-in [LikeC4](../../../diagrams-as-code/references/likec4.md) HTML portals under `site/` per [mounted portals](references/configuration.md#mounted-portals).

## Gotchas

### Build diagnostics

- **Read errors from the top**: Strict builds print `file:line:col` before tracebacks and emit ANSI even when piped.
- **Strict mode skips Markdown syntax checks**: Unclosed fences and unknown icons build silently, so inspect rendered pages directly.

### Configuration and branding

- **Set `site_url` accurately**: `llmstxt` aborts without it, and wrong prefixes break sitemaps and instant nav per [configuration](references/configuration.md).
- **Pre-1.0 limits**: Version 0.1.x drops unsupported MkDocs Python plugins silently, rejects `docs_dir = "."`, breaks on uv symlinks, and lacks `serve --strict`.
- **Optional Fmind theme**: `~/.agents/themes/zensical/fmind.css` defines light-mode color tokens only, while `[project.theme.font]` in [zensical.toml](templates/zensical.toml) sets Google Sans and Google Sans Code.
- **Preserve site branding**: Keep customer branding and generate Fmind visuals via [diagrams-as-code](../../../diagrams-as-code/SKILL.md).

## Documentation

### Zensical docs

- [Get started](https://zensical.org/docs/get-started/)
- [Configuration](https://zensical.org/docs/setup/basics/)
- [Plugins](https://zensical.org/docs/compatibility/mkdocs/plugins/)
- [Publishing](https://zensical.org/docs/publish-your-site/)
- [zensical/zensical](https://github.com/zensical/zensical)

### Companion guides

- [standalone](references/standalone.md)
- [migration](references/migration.md)
- [authoring](references/authoring.md)
- [configuration](references/configuration.md)
- [humanize](../../../humanize/SKILL.md)
