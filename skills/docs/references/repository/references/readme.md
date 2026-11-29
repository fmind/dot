# README Standard

Answer three questions fast: **Is this for me? What will I get? How do I try it?**

## Workflow

1. **Inspect**: check manifests, entry points, supported platforms, install paths, and public anchors; separate shipped behavior from roadmap.
1. **Match README ceremony to the repo tier** ([github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model)):
   - **Plain README (default for `Lean / Solo`, private/infra, and Zensical-backed repos)**: title, 1-sentence concrete outcome, 1 to 2 plain paragraphs, concrete `## Quickstart` (plus `## Development` or tasks), and license link. Skip logos, badges, diagrams, and `## When not to use`.
   - **Showcase OSS README (public flagship repos; adapt [README starter](../templates/README.md))**: centered SVG logo, name, 1-sentence tagline, 3 to 4 verified badges, 2 short concrete plain-English paragraphs (no throat-clearing, em dashes, or middot strips; literal CLI commands/flags in backticks are fine), 3 crisp (~10-word) bullets, early concrete `## Quickstart` (+ optional VHS GIF), `## How it works` with one dark-mode-safe framed mini C1/C2 diagram + 3 to 4 bullets, `## When not to use`, and clean single-line footer links (`LICENSE` plus real docs/policy files only). Never force Technical Details tables, Project Map tables, or uncompared Benchmarks onto a README.
1. **Verify**: execute the install and quickstart in a clean environment with synthetic data, then check light/dark rendering at desktop and mobile widths and confirm every badge and link resolves.

## Visual Identity & Badges

- **Self-contained SVG logo** (`docs/assets/logo.svg`, ~96–128 px mark with `viewBox` and explicit dimensions): pure vector paths/shapes, outlined lettering, no scripts, remote loads, or system-font dependencies; keep project name/purpose as real text outside the image.
- **Theme & viewport**: support light and dark GitHub themes (single mark or `<picture>` fallback) and mobile/desktop widths without tiny text or horizontal scroll.
- **Concept illustrations**: hero diagram below the opening plus 1 visual per core mechanism via [Typst](../../../../diagrams-as-code/references/typst.md) (`docs/assets/<concept>.png` at 2x `192 PPI` with `<concept>.typ` committed beside it; optional `.svg`) or the [SVG guide](../../../../diagrams-as-code/references/svg/GUIDE.md) (opaque light card, full text equivalent, link to full-size asset); use [D2](../../../../diagrams-as-code/references/d2.md) for routed architecture graphs and reserve [Mermaid](../../../../diagrams-as-code/references/mermaid.md) for inline contributor/reference docs.
- **Brand & URLs**: follow customer branding or [diagrams-as-code](../../../../diagrams-as-code/SKILL.md) + `~/.agents/DESIGN.md`; use relative paths by default (verify absolute URLs when publishing to PyPI/docs sites, and never link local-only assets from a published README).
- **Badges with evidence**: use one row of 3–4 consistent badges with alt text and evidence links: **CI** (branch-scoped workflow runs), **Release/package** (once published), **Compatibility** (checked runtime metadata), and **License** (`LICENSE`). Omit novelty/vanity badges, unverified claims, and third-party badges on private repos.

## Gotchas

- **Quickstart before architecture**: never open with abstract throat-clearing (`"Applications often lose track..."`) or put `How it works` ahead of a concrete, realistic `Quickstart` (avoid gimmicky `"Try it in 30 seconds"` headings and toy `foo/bar` data).
- **Do not force doc patterns onto READMEs**: skip Technical Details tables, Project Map tables, and standalone Benchmarks sections lacking a comparative baseline; prefer a framed dark-mode-safe mini C1/C2 diagram, `When not to use`, and clean single-line footer links (see [README example](../../../../humanize/references/examples/docs.md#4-repository-readme)).

## Documentation

- [GitHub README guidance](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes), [workflow badges](https://docs.github.com/en/actions/how-tos/monitor-workflows/add-a-status-badge), [theme-aware pictures](https://docs.github.com/en/get-started/writing-on-github/getting-started-with-writing-and-formatting-on-github/quickstart-for-writing-on-github), [humanize](../../../../humanize/SKILL.md)
