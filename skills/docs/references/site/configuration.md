# Zensical Configuration & Markdown

Options beyond [zensical.toml](templates/zensical.toml) under `[project]`. Check the [supported plugins](https://zensical.org/docs/compatibility/mkdocs/plugins/) and [releases](https://github.com/zensical/zensical/releases) first.

## Theme features

- **Instant nav requires `site_url`**: Drop `navigation.instant` for offline builds.
- **Tabs and conflicts**: `navigation.tabs` needs 3+ sections above 1220 px.
- `navigation.indexes` conflicts with `toc.integrate`, and `navigation.prune` conflicts with `navigation.expand`.
- **Copy as Markdown**: `content.action.copy` renders only on pages matched by `llmstxt.sections`.
- **Scope link previews**: Restrict previews to avoid raw Mermaid tooltips and hero `.md-button` CTAs.

```toml
[[project.markdown_extensions.zensical.extensions.preview.configurations]]
targets.include = ["reference/*", "glossary.md"]
```

## Plugins

Enable under `[project.plugins.<name>]`, using `[[project.plugins]]` for multi-instance plugins like `optimize` and `[project] strict = true`.

Unknown keys error, `gen-files` and `hooks` never run, and `exclude_docs`, `draft_docs`, and `not_in_nav` are native.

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

External packages: `mkdocstrings-python` (enable `mkdocstrings` + `api-autonav`), `mkdocs-jupyter`, and `squidfunk/mike` with `mkdocs.yml` for versioned docs.

## Look, feel, and customization

- **Variant and palette**: Use `"modern"` (or `"classic"` for MkDocs CSS), with `primary = "custom"` and `accent = "custom"` for `fmind.css`.
- **Fonts and language**: `font = false` blocks external requests. Override `--md-text-font` or `--md-code-font` (never `font-family`), and search stays English.
- **CSS, JS, and overrides**: Register `docs/` assets in `extra_css` and `extra_javascript`, wrapping re-init in `document$.subscribe(() => { ... })`.
- Set `theme.custom_dir = "overrides"` to extend `base.html`, avoiding Python calls in MiniJinja.
- **Consent**: Pair `[project.extra.analytics]` with `[project.extra.consent]` and `<a href="#__consent">` in `copyright`.
- **Macros and Spark**: Enable macros with `on_undefined = "strict"` and Spark `@if`/`@var`/`@use`.

## Zensical Markdown & Page Hygiene

- **One H1 and source `.md` links**: Set frontmatter `description` on every page and map moved pages in `redirects`.
- Link `../guides/configuration.md#env` and escape literal brackets as `\[`.
- **4-space syntax blocks**: Indent `!!!`/`???` admonitions, `=== "Tab"` bodies, and annotations by 4 spaces (never GitHub `> [!IMPORTANT]`).
- Keep indentation aligned with [dprint](../../../mise/references/dprint.md#gotchas) `pythonMarkdown`.
- **Tested snippets**: Include code via `--8<-- "src/pkg/module.py"` or `:name` (`[start:name]`/`[end:name]`) with `check_paths = true`.
- **Diagrams and tooltips**: `zensical.toml` enables Mermaid superfences ([mermaid](../../../diagrams-as-code/references/mermaid.md)).
- Glossary `abbreviations.md` uses blank-line-separated `*[CLI]: ...` with `snippets.auto_append`.
- **Frontmatter**: Use `hide: [navigation, toc, footer]`, `icon:`, `status: new`, or `search: {exclude: true}` per page.
- **Commands**: Keep `bash` fences free of `$ ` prompts, put output in `text` fences, and enable `markdown-exec` on trusted repos only.
- **Curate `llms.txt`**: Narrow `sections` when archives bloat it, noting unlisted pages lose Copy as Markdown.
