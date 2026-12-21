# README Standard

Answer three questions fast: **Is this for me? What will I get? How do I try it?**

## Workflow

1. **Inspect**: check manifests, entry points, supported platforms, install paths, and public anchors. Separate shipped behavior from roadmap.
1. **Match README ceremony to the repo tier** ([github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model) and [README example](../../../../humanize/references/examples/docs.md#4-repository-readme)):
   - **Plain README** (`Lean / Solo`, private/infra, Zensical-backed): title, 1-sentence outcome, 1 to 2 plain paragraphs, concrete `## Quickstart` (plus `## Development`/tasks), and license link.
   - **Showcase OSS README** (public flagship, adapted from [README starter](../templates/README.md)): follow the calibrated layout in [README example](../../../../humanize/references/examples/docs.md#4-repository-readme) with concrete plain copy (literal CLI commands/flags in backticks are fine) and real footer links only.
1. **Verify**: execute the install and quickstart in a clean environment with synthetic data, then check light/dark rendering at desktop and mobile widths and confirm every badge and link resolves.

## Visual Identity & Badges

- **Self-contained SVG logo** (`docs/assets/logo.svg` or `.github/assets/logo.svg`, ~96–128 px mark with `viewBox` and explicit dimensions): pure vector paths/shapes, outlined lettering, and no scripts, remote loads, or system-font dependencies. Keep project name/purpose as real text outside the image.
- **Theme & viewport**: support light and dark GitHub themes (single mark or `<picture>` fallback) and mobile/desktop widths without tiny text or horizontal scroll.
- **Concept illustrations**: add a hero diagram below the opening plus 1 visual per core mechanism.
  - Render via [Typst](../../../../diagrams-as-code/references/typst.md) (`docs/assets/<concept>.png` or `.github/assets/<concept>.png` at 2x `192 PPI` with `<concept>.typ` committed beside it, and optional `.svg`) or the [SVG guide](../../../../diagrams-as-code/references/svg/GUIDE.md) (opaque light card, full text equivalent, link to full-size asset).
  - Use [D2](../../../../diagrams-as-code/references/d2.md) for routed architecture graphs and reserve [Mermaid](../../../../diagrams-as-code/references/mermaid.md) for inline contributor/reference docs.
- **Brand & URLs**: follow customer branding or [diagrams-as-code](../../../../diagrams-as-code/SKILL.md) + `~/.agents/DESIGN.md`. Use relative paths by default (verify absolute URLs when publishing to PyPI/docs sites, and never link local-only assets from a published README).
- **Badges with evidence**: use one row of 3–4 consistent badges with alt text and evidence links: **CI** (branch-scoped workflow runs), **Release/package** (once published), **Compatibility** (checked runtime metadata), and **License** (`LICENSE`).
  - Omit novelty/vanity badges, unverified claims, and third-party badges on private repos.

## Gotchas

- **Quickstart before architecture**: avoid abstract throat-clearing, gimmicky `"Try it in 30 seconds"` headings, toy `foo/bar` data, or placing `How it works` ahead of a concrete `Quickstart`.

## Documentation

- [GitHub README guidance](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes), [workflow badges](https://docs.github.com/en/actions/how-tos/monitor-workflows/add-a-status-badge), [theme-aware pictures](https://docs.github.com/en/get-started/writing-on-github/getting-started-with-writing-and-formatting-on-github/quickstart-for-writing-on-github), [humanize](../../../../humanize/SKILL.md)
