# Migration

Move MkDocs, Material for MkDocs, or Hugo sites to Zensical without touching production until the new build is verified.

Publishing requires separate authorization.

## Inventory first

1. **Capture the published surface**: Record paths, anchors, nav, assets, canonical URLs, redirects, feeds, hosting prefix, and sitemap (`find site -name '*.html'`).
1. **Audit customizations**: Check plugins, extensions, overrides, hooks, and CI against the [supported plugin list](https://zensical.org/docs/compatibility/mkdocs/plugins/).
   - Unsupported plugins are silently ignored.
1. Bridge migrations with `nav-weight`, `markdownextradata`, or `include-markdown`, writing new content with explicit `nav`, `macros`, and snippets.

## MkDocs and Material for MkDocs

Zensical reads `mkdocs.yml` directly for incremental migration.

1. **Build unchanged `mkdocs.yml`**: Add `zensical` (`UV_MALWARE_CHECK=1 uv add --dev zensical`) and run `uv run --locked zensical build --clean --strict`.
1. **Preserve Material styling if needed**: Set `theme.variant: classic` when custom CSS or JS expects Material DOM, adopting `modern` separately.
1. **Diff outputs**: Compare pages, nav, search, blog, tags, API pages, and redirects against MkDocs.
1. **Replace unsupported features**: Swap `gen-files` for `api-autonav` or committed files, and swap `hooks` for native plugins or overrides.
   - Replace `mkdocs gh-deploy` with [docs.yml](templates/docs.yml) and `get-deps` with explicit dependencies.
1. Use native `exclude_docs`, `draft_docs`, and `not_in_nav`, noting `remote_branch` and `remote_name` have no equivalent.
1. **Port overrides and versioning**: Port Material overrides to MiniJinja without Python calls.
   - Pin a reviewed commit SHA for `squidfunk/mike` with `mkdocs.yml` when keeping versioned docs.
1. **Cut over**: Switch tasks and CI to `zensical`, drop MkDocs deps, and convert `mkdocs.yml` to `zensical.toml` only if simpler.

## Hugo

1. **Scaffold and port content**: Scaffold in scratch, move prose into `docs/`, and replace shortcodes or templates with Zensical Markdown or generated files.
1. **Map front matter and URLs**:

| Hugo field or path     | Zensical mapping                                            |
| ---------------------- | ----------------------------------------------------------- |
| `title`, `description` | Keep as page frontmatter.                                   |
| `_index.md`            | Rename to `index.md`.                                       |
| `weight`               | Replace with explicit `nav` entries.                        |
| `tags`                 | Map to the `tags` plugin.                                   |
| `aliases`              | Map `/posts/old/` to source `.md` paths in `redirect_maps`. |
| `blog` post URLs       | Set `post_url_format` if `{date}/{slug}` alters URLs.       |

1. **Move static assets and retire Hugo**: Move assets under `docs/`, keep the hosting prefix in `site_url`, and remove Hugo files after cutover.
   - Diff old and new URLs (with trailing slashes), pass `--strict`, and complete visual review first.
