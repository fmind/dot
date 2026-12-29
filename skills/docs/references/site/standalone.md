# Standalone Documentation Sites and Courses

Opt-in setup for standalone Zensical documentation repositories and course sites.

[site](GUIDE.md) owns default project docs, and [migration](migration.md) owns MkDocs and Hugo migrations.

## Workflow

### 1. Bootstrap the repository layer

- Follow [github/bootstrap](../../../github/references/bootstrap.md) for `LICENSE`, `AGENTS.md`, `security.yml`, `arbitre.yaml`, and `dependabot.yml`.
- Initialize with `uv init --bare <slug>`, set `package = false`, `preview-features = ["audit-command", "malware-check"]`, and `exclude-newer = "2d"` under `[tool.uv]`, and add `zensical`.

```bash
uv init --bare <slug>
# Configure [tool.uv] (package = false, preview-features = ["audit-command", "malware-check"], exclude-newer = "2d") first, then:
UV_MALWARE_CHECK=1 uv add --dev zensical
```

### 2. Copy starter configs and ignore rules

- Copy [mise.toml](templates/mise.toml), [lefthook.yml](templates/lefthook.yml), and [dprint.jsonc](../../../mise/templates/dprint.jsonc) (add `"list.indentKind": "pythonMarkdown"` under `markdown`).
- Copy [typos.toml](templates/typos.toml) as `.typos.toml`, [betterleaks.toml](../../../code-security/templates/betterleaks.toml) as `.betterleaks.toml`, and [docs.yml](templates/docs.yml), aligning `.python-version` with `mise.toml`.
- Add `site/`, `.cache/`, and `.venv/` to `.gitignore` so `lychee` and `typos` skip generated files.
- Note that [betterleaks.toml](../../../code-security/templates/betterleaks.toml) skips `.venv/` (plus standard tool caches and build folders) while never skipping `.cache/` or `.env*`.

### 3. Add optional branding and course assets

- Copy `~/.agents/themes/zensical/fmind.css` to `docs/stylesheets/fmind.css` for light-mode tokens and `[data-md-color-scheme="slate"]` Mermaid dark-mode overrides.
- Set Google Sans and Google Sans Code under `[project.theme.font]`.
- Copy [abbreviations.md](templates/abbreviations.md) to `includes/abbreviations.md` for glossaries.
- Copy [lesson.md](templates/lesson.md) for interactive workshops.

### 4. Verify locally before publishing

- Serve locally and inspect desktop and `390x844` renders with [playwright](../../../web-frontend/references/playwright.md) or [chrome-devtools](../../../web-frontend/references/chrome-devtools.md).
- Run Vale per [humanize](../../../humanize/SKILL.md#align--pre-send-gate) and `lychee` before public launches.

```bash
uv run --locked zensical serve -a 127.0.0.1:${PORT:-8000}
vale --no-global --config ~/.config/vale/.vale.ini docs/
```

## Documentation

- [Zensical publishing](https://zensical.org/docs/publish-your-site/)
- [site](GUIDE.md)
- [configuration](configuration.md)
- [authoring](authoring.md)
