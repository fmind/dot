# Migration

Move MkDocs, Material for MkDocs, or Hugo sites to Zensical without touching production until the new build is verified.

Publishing requires separate authorization.

## Inventory first

### 1. Capture the published surface

- Record paths, anchors, nav, assets, canonical URLs, redirects, feeds, hosting prefix, and sitemap.

```bash
find site -name '*.html'
```

### 2. Audit build customizations

- Check plugins, Markdown extensions, overrides, hooks, and CI steps against the [supported plugin list](https://zensical.org/docs/compatibility/mkdocs/plugins/), noting unsupported plugins are silently ignored.
- Bridge migrations with `nav-weight`, `markdownextradata`, or `include-markdown`, while writing new content with explicit `nav`, `macros`, and snippets.

## MkDocs and Material for MkDocs

Zensical reads `mkdocs.yml` directly for incremental migration.

### 1. Build unchanged `mkdocs.yml`

- Add Zensical and confirm strict builds pass against the existing configuration.

```bash
UV_MALWARE_CHECK=1 uv add --dev zensical
uv run --locked zensical build --clean --strict
```

### 2. Preserve Material styling if needed

- Set `theme.variant: classic` when custom CSS or JS expects Material DOM, adopting `modern` separately.

### 3. Diff outputs

- Compare pages, nav, search, blog, tags, API pages, and redirects against MkDocs.

### 4. Replace unsupported features

- Replace `gen-files` with `api-autonav` or committed files, `hooks` with native plugins or overrides, `mkdocs gh-deploy` with [docs.yml](templates/docs.yml), and `get-deps` with explicit deps.
- Use native `exclude_docs`, `draft_docs`, and `not_in_nav`, noting `remote_branch` and `remote_name` have no equivalent.

### 5. Port overrides and versioning

- Port Material overrides to MiniJinja, replacing Python calls with filters or tests.
- Pin a reviewed commit SHA for `squidfunk/mike` with `mkdocs.yml` when keeping versioned docs.

### 6. Cut over

- Switch tasks and CI to `zensical`, drop MkDocs deps, and convert `mkdocs.yml` to `zensical.toml` only if simpler.

## Hugo

### 1. Scaffold and port content

- Scaffold in scratch, then move prose into `docs/` and replace shortcodes or templates with Zensical Markdown or generated files.

### 2. Map front matter and URLs

| Hugo field or path     | Zensical mapping                                            |
| ---------------------- | ----------------------------------------------------------- |
| `title`, `description` | Keep as page frontmatter.                                   |
| `_index.md`            | Rename to `index.md`.                                       |
| `weight`               | Replace with explicit `nav` entries.                        |
| `tags`                 | Map to the `tags` plugin.                                   |
| `aliases`              | Map `/posts/old/` to source `.md` paths in `redirect_maps`. |
| `blog` post URLs       | Set `post_url_format` if `{date}/{slug}` alters URLs.       |

### 3. Move static assets and retire Hugo

- Move static assets under `docs/` and keep the hosting prefix in `site_url`.
- Diff old and new URLs including trailing slashes, pass `--strict` plus visual review, and then remove Hugo config, themes, tasks, and CI.

## Documentation

- [Migrate from MkDocs](https://zensical.org/docs/compatibility/mkdocs/migration/)
- [Plugin compatibility](https://zensical.org/docs/compatibility/mkdocs/plugins/)
- [Versioning with mike](https://zensical.org/docs/compatibility/mkdocs/mike/)
- [Redirects](https://zensical.org/docs/setup/redirects/)
