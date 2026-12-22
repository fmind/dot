# README Standard

Answer three questions fast: **Is this for me? What will I get? How do I try it?**

## Workflow

### 1. Inspect

- Check manifests, entry points, supported platforms, install paths, and public anchors, separating shipped behavior from roadmap.

### 2. Match README ceremony to the repo tier

- Choose your tier from [github/bootstrap](../../../../github/references/bootstrap.md#repository-tiers-canonical-model) and the [README example](../../../../humanize/references/examples/docs.md#4-repository-readme).
- **Plain README** (Lean / Solo, private, or Zensical-backed repos): Include title, 1-sentence outcome, 1 to 2 plain paragraphs, concrete `## Quickstart`, development tasks, and license link.
- **Showcase OSS README** (public flagship repos): Adapt the [README starter](../templates/README.md) with concrete plain copy and real footer links only.

### 3. Verify

- Run the install and quickstart in a clean environment with synthetic data.
- Check light and dark rendering at desktop and mobile widths, confirming every badge and link resolves.

## Visual Identity & Badges

### Logo and diagrams

- **Self-contained SVG logo**: Save a 96-128 px mark with `viewBox` and explicit dimensions at `docs/assets/logo.svg` or `.github/assets/logo.svg`, using outlined lettering and zero scripts or remote loads.
- **Keep real text outside**: Render the project name and purpose as real text outside the image, supporting light and dark GitHub themes and responsive widths.
- **Overview diagram**: Default to a compact inline [Mermaid](../../../../diagrams-as-code/references/mermaid/GUIDE.md) flowchart (focused on one clear mental model, using native GitHub theming without hardcoded colors) for fast, diffable edits with zero binary assets.
- **Optional rendered hero**: Add a [Typst](../../../../diagrams-as-code/references/typst.md) 2x PNG (with `.typ` source committed beside it) or [SVG](../../../../diagrams-as-code/references/svg/GUIDE.md) card only for flagship showcases that need custom visual polish.
- **Architecture graphs**: Keep Mermaid for inline contributor docs and ADRs, escalating to opt-in [LikeC4](../../../../diagrams-as-code/references/likec4.md) only on demand for interactive multi-container C4 models.

### Branding and badges

- **Brand and asset URLs**: Follow customer branding or [diagrams-as-code](../../../../diagrams-as-code/SKILL.md) with `~/.agents/DESIGN.md`, using relative paths by default and verifying absolute URLs for published packages.
- **Consistent badge row**: Show one row of 3 to 4 badges with alt text and evidence links, omitting vanity badges, unverified claims, and third-party badges on private repos.
- **CI and release badges**: Link CI to branch-scoped workflow runs and release badges only after publishing.
- **Compatibility and license badges**: Derive compatibility from checked runtime metadata and link the license badge directly to `LICENSE`.

## Gotchas

- **Quickstart before architecture**: A compact 1-row overview diagram may sit above Highlights to show the mental model fast, while full architecture details (`How it works`) stay below a concrete `Quickstart`. Avoid abstract throat-clearing, gimmicky `"Try it in 30 seconds"` headings, and toy `foo/bar` data.

## Documentation

- [GitHub README guidance](https://docs.github.com/en/repositories/managing-your-repositorys-settings-and-features/customizing-your-repository/about-readmes)
- [GitHub workflow badges](https://docs.github.com/en/actions/how-tos/monitor-workflows/add-a-status-badge)
- [Theme-aware pictures](https://docs.github.com/en/get-started/writing-on-github/getting-started-with-writing-and-formatting-on-github/quickstart-for-writing-on-github)
- [humanize](../../../../humanize/SKILL.md)
