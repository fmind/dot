# Zensical Configuration

Options beyond [zensical.toml](../templates/zensical.toml) under `[project]`, checking the [plugin list](https://zensical.org/docs/compatibility/mkdocs/plugins/) and [releases](https://github.com/zensical/zensical/releases) first.

## Theme features

Adjust `[project.theme].features` only when needed per [navigation flags](https://zensical.org/docs/setup/navigation/).

- **Instant nav requires `site_url`**: Drop `navigation.instant` for offline builds.
- **Tabs and conflicts**: `navigation.tabs` needs 3+ top-level sections above 1220 px, `navigation.indexes` conflicts with `toc.integrate`, and `navigation.prune` conflicts with `navigation.expand`.
- **Copy as Markdown**: `content.action.copy` renders only on pages matched by `llmstxt.sections`.
- **Scope link previews**: Restrict previews to avoid raw Mermaid tooltips and hero `.md-button` CTAs.

```toml
[[project.markdown_extensions.zensical.extensions.preview.configurations]]
targets.include = ["reference/*", "glossary.md"]
```

## Plugins

Enable under `[project.plugins.<name>]`, using `[[project.plugins]]` for multi-instance plugins like `optimize` and `[project] strict = true` for strict mode.

Unknown keys error, `gen-files` and `hooks` never run, and `exclude_docs`, `draft_docs`, and `not_in_nav` are native.

### Built-in plugins

| Plugin              | Purpose                                                                          |
| ------------------- | -------------------------------------------------------------------------------- |
| `llmstxt`           | `llms.txt` and Markdown copies for `sections` globs                              |
| `social`            | Open Graph cards under `.cache/`                                                 |
| `privacy`           | Local font and Mermaid vendoring (`zensical.toml` mirrors `unpkg.com/mermaid@*`) |
| `optimize`          | PNG (`pngquant` on `PATH`) and JPEG compression                                  |
| `minify`            | Minifies HTML, CSS, and JS                                                       |
| `meta-descriptions` | Meta description tags from page content                                          |
| `redirects`         | `redirect_maps` for pages and anchors                                            |
| `blog` / `rss`      | `docs/blog/posts/`, `.authors.yml`, `match_path` RSS                             |
| `tags`              | Indexes via `<!-- material/tags -->`                                             |
| `markdown-exec`     | Build-time fence execution (trusted repos only)                                  |
| `offline`           | `file://` search (disable instant nav, analytics, repo, comments)                |

### External packages and forks

| Tool                  | Requirement                                                        |
| --------------------- | ------------------------------------------------------------------ |
| `mkdocstrings-python` | Add to `dev`, uncomment `mkdocstrings` + `api-autonav` (no import) |
| `mkdocs-jupyter`      | External package to render notebooks                               |
| `mike`                | `squidfunk/mike` fork with `mkdocs.yml` for versions               |

## Look and feel

- **Variant and palette**: Use `"modern"` (or `"classic"` for MkDocs CSS), with `primary = "custom"` and `accent = "custom"` for `~/.agents/themes/zensical/fmind.css`.
- **Fonts and language**: `font = false` blocks external requests, override `--md-text-font` or `--md-code-font` (never `font-family`), and search stays English.

## Customization

- **CSS and JS**: Register `docs/` files in `extra_css` and `extra_javascript`, wrapping re-init in `document$.subscribe(() => { ... })`.
- **Templates**: Set `theme.custom_dir = "overrides"` to extend `base.html`, avoiding Python calls in MiniJinja.

## Analytics, privacy, & shared content

- **Consent and privacy**: Pair `[project.extra.analytics]` with `[project.extra.consent]`, add `<a href="#__consent">` in `copyright`, and audit assets via [privacy](#built-in-plugins).
- **Snippets, macros, and Spark**: Use `--8<-- "path/file.py"` with `check_paths = true`, macros with `on_undefined = "strict"`, and `@if`/`@var`/`@use` for Spark.

## Mounted portals

Mount sub-apps under `site/` **after** `zensical build --clean --strict`, keeping generated HTML out of `docs/`.

- **LikeC4 C4 explorer**: Build per [likec4](../../../../diagrams-as-code/references/likec4.md) and link via full `site_url`-rooted `nav` entries.

```bash
likec4 build --base /<slug>/architecture/ --use-hash-history --output-single-file -o site/architecture architecture
```

## Documentation

- [Basics](https://zensical.org/docs/setup/basics/)
- [Navigation](https://zensical.org/docs/setup/navigation/)
- [Data privacy](https://zensical.org/docs/setup/data-privacy/)
- [Redirects](https://zensical.org/docs/setup/redirects/)
- [Customization](https://zensical.org/docs/customization/)
