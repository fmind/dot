---
name: likec4
description: "Author opt-in LikeC4 C4 architecture models, validate in CI, and build interactive static explorers."
---

# LikeC4 Architecture Models (Opt-In)

Use LikeC4 for multi-container or multi-service systems that benefit from one validated C4 model (`architecture/*.c4`) with interactive `Context -> Container -> Component` drill-down. For single-service CLIs and libraries, stay on [d2](d2.md) `layers:` to avoid adding Node.js to the repo.

## Workflow

### 1. Pin per project and model once

- Pin `node` and `"npm:likec4"` in the adopting repo's `mise.toml`, re-lock with `mise lock`, and keep sources under `architecture/` (never force Node into minimal starters).
- Define `specification` element kinds (`actor`, `system`, `container`, `component`, `datastore`, `external`), declare the shared `model` (systems, containers, typed relationships with protocols), and expose focused `views` (an `index` Context view plus scoped `of <system>` Container and Component views).

### 2. Format and validate in CI

- Wire `likec4 format architecture` into `format` and read-only `likec4 validate --max-warnings 0 architecture` into `check` (validates syntax, semantics, and layout drift without a browser).

```bash
likec4 format architecture
likec4 validate --max-warnings 0 architecture
```

### 3. Preview locally, build static portal, and export text graphs

- Mount `site/architecture` after `zensical build --clean --strict` per [mounted portals](../../docs/references/site/references/configuration.md#mounted-portals) so GitHub Pages serves the interactive explorer alongside project docs.
- Use `likec4 gen d2 --outdir ...`, `likec4 gen mermaid --outdir ...`, or `likec4 export json` for portable diagrams or machine-readable diffs in CI without Playwright.

```bash
likec4 start --listen 127.0.0.1 architecture
likec4 build --base /<slug>/architecture/ --use-hash-history --output-single-file -o site/architecture architecture
```

## Gotchas

- **Avoid `likec4 export png`/`jpg` in CI**: Image export requires headless Chromium or Playwright, so prefer `--output-single-file` static HTML builds or `likec4 gen d2`/`mermaid` in CI and inspect locally when raster images are needed.
- **Bind dev server to loopback**: Pass `--listen 127.0.0.1` to `likec4 start` so local previews never bind all interfaces.
- **Keep `--use-hash-history` on static hosts**: GitHub Pages has no SPA fallback route, so hash history (`/#/view/...`) prevents 404s on deep links and refreshes.
- **Prevent model drift and stay at C4 grain**: Update `architecture/*.c4` in the same change as any new container, datastore, or external dependency, and use opt-in `tach` ([python/hardening](../../python/references/foundation/references/hardening.md)) for enforced Python module graphs instead of hand-drawing fine-grained code boxes.

## Documentation

- [LikeC4 docs](https://likec4.dev/)
- [LikeC4 CLI reference](https://likec4.dev/tooling/cli/)
- [likec4/likec4](https://github.com/likec4/likec4) ([releases](https://github.com/likec4/likec4/releases))
- Companion guides: [d2](d2.md) (single-service C4 `layers:`), [docs/site](../../docs/references/site/GUIDE.md) (mounting into Zensical).
