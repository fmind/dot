---
name: likec4
description: "Author opt-in LikeC4 C4 architecture models, validate in CI, and build interactive static explorers."
---

# LikeC4 Architecture Models (Opt-In)

Use LikeC4 opt-in and on demand for multi-container or multi-service systems that benefit from one validated C4 model (`architecture/*.c4`) with interactive `Context -> Container -> Component` drill-down.

For single-service CLIs, libraries, and GitHub ADRs, stay on native [mermaid](mermaid/GUIDE.md) instead of adding a separate C4 model.

## Workflow

### 1. Pin per project and model once

- Pin `node` and `"npm:likec4"` in the adopting repo's `mise.toml`, re-lock, and keep sources under `architecture/` (never force Node into minimal starters).
- Define `specification` element kinds (`actor`, `system`, `container`, `component`, `datastore`, `external`), declare the shared `model`, and expose focused `views` (an `index` Context view plus scoped `of <system>` views).

```bash
# Re-lock after pinning node and "npm:likec4" in mise.toml:
mise lock
```

### 2. Format and validate in CI

- Wire format and read-only `--max-warnings 0` validation into project tasks to catch syntax, semantic, and layout drift without a browser.

```bash
likec4 format architecture
likec4 validate --max-warnings 0 architecture
```

### 3. Preview locally, build static portal, and export text graphs

- Mount `site/architecture` after `zensical build --clean --strict` per [mounted portals](../../docs/references/site/references/configuration.md#mounted-portals) so GitHub Pages serves the explorer alongside project docs.
- Generate Mermaid or JSON exports for portable diagrams and machine-readable CI diffs without Playwright.

```bash
likec4 start --listen 127.0.0.1 architecture
likec4 build --base /<slug>/architecture/ --use-hash-history --output-single-file -o site/architecture architecture
# Optional portable text exports without Playwright:
likec4 gen mermaid --outdir out/mmd architecture
likec4 export json architecture > architecture.json
```

## Gotchas

- **Avoid `likec4 export png`/`jpg` in CI**: Image export requires headless Chromium or Playwright, so prefer `--output-single-file` static HTML builds or text exports in CI.
- **Bind dev server to loopback**: Pass `--listen 127.0.0.1` to `likec4 start` so local previews never bind all interfaces.
- **Keep `--use-hash-history` on static hosts**: GitHub Pages has no SPA fallback route, so hash history (`/#/view/...`) prevents 404s on deep links and refreshes.
- **Update models with code changes**: Edit `architecture/*.c4` in the same change as any new container, datastore, or external dependency to prevent drift.
- **Stay at C4 grain**: Use opt-in `tach` per [python/hardening](../../python/references/foundation/references/hardening.md) for enforced Python module graphs instead of hand-drawing fine-grained code boxes.

## Documentation

- [LikeC4 docs](https://likec4.dev/)
- [LikeC4 CLI reference](https://likec4.dev/tooling/cli/)
- [likec4/likec4](https://github.com/likec4/likec4)
- [LikeC4 releases](https://github.com/likec4/likec4/releases)
- [mermaid](mermaid/GUIDE.md) (inline Markdown and GitHub ADRs)
- [docs/site](../../docs/references/site/GUIDE.md) (mounting into Zensical)
