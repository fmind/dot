---
name: ui-design
description: "Design calm, high-clarity websites: surface modes, type hierarchy, copy firewall, page patterns, and AI UX."
---

# UI Design Craft

Design calm, luminous, high-clarity web interfaces inspired by Google Workspace and Material Design 3 ([M3](https://m3.material.io/)).

Apply `~/.agents/DESIGN.md` tokens on personal sites or the customer's design system on client work, never mixing brands.

## Surface Modes and Visual Hierarchy

- **Surface mode**: Choose marketing bands, a single workspace, or a two-pane workspace using `~/.agents/DESIGN.md` widths, radii, colors, and elevation rules.
- **Weight discipline**: Lead with Regular `400` and Medium `500` for headings, nav, labels, and buttons, reserving `700` sparingly for brand anchors or key metrics.
- **M3 type roles**: Display `clamp(2.25rem, 4.5vw, 3.5rem)`, Headline `28` to `36px`, Title `20` to `22px`, Body `16` to `18px`, and sentence-case Label `12` to `14px`.
- **Readability**: Display leading `1.12` to `1.2` with tracking `-0.02em` to `-0.03em`, body leading `1.55` to `1.65`, `45` to `70ch`, and `text-wrap: balance`.
- **Tonal layering**: Use `80` to `120px` desktop (`56` to `72px` mobile) spacing and stepped surfaces over nested borders.
- Reserve dark form-control borders for interactive inputs, keeping hairlines for quiet dividers.
- **Motion**: Animate interactive state shifts with `150` to `250ms cubic-bezier(0.2, 0, 0, 1)` and honor `prefers-reduced-motion: reduce`.

## Prompt-to-Copy Firewall

Pair visible copy with [humanize](../../humanize/SKILL.md), keeping targeting briefs and legal friction off landing surfaces.

- **Persona Firewall**: Never repeat brief labels like "for teams without IT" or "under NDA" in public heroes, and strip meta-language ("calm") and hype.
- **Hero (`0` to `5s`)**: One 3-to-8 word headline, one sentence under 22 words, one verb-led primary CTA, and one quiet secondary link. Keep VAT, NDA, and warnings out.
- **Cards and pricing**: Pair 3-to-6 word benefit titles with 1 to 2 lines of proof and a visual crop.
- Pricing shows the headline price, 3 to 5 bullets, and one `/terms` link.
- **FAQ, legal, and privacy**: Route NDA clauses, licensing caveats, residency rules, and security reminders into `<details>` or dedicated legal pages.

## Page Patterns and AI UX

- **Seven-beat arc**: Sticky header (`64` to `72px`, 3 to 5 links, one primary CTA), focused hero (5/7 split or centered frame), and monochrome proof strip.
- **Body and closing**: Alternating 5/7 stories or 2 to 3 tonal cards, up to 3 pricing tiers (`tabular-nums`), hairline `<details>` FAQ, tint CTA, and quiet footer.
- **Button hierarchy**: One solid pill primary button (`min-h-[44px]`, `px-6`, Medium `500`), tonal or hairline secondary, and text-link tertiary.
- **Show, do not tell**: Frame crisp UI crops, vector diagrams, or real icons on padded tonal stages instead of plain grey text rectangles or shrunk full screens.
- **Responsive baseline**: Pair CSS Grid, Flexbox, `@container` queries, and `aspect-ratio` for zero CLS while keeping DOM order matched to visual and keyboard order.
- **AI UX ([PAIR](https://pair.withgoogle.com/guidebook/))**: Separate deterministic checks from AI summaries with inline evidence, and keep 1 to 3 primary controls visible.
- Preserve user input with plain-language recovery and confirm or undo steps before destructive actions.

## Four-Pass Autonomous Site Workflow

1. **Copy and IA freeze**: Draft the section map, exact headlines, CTAs, and FAQ/legal triage through this firewall and [humanize](../../humanize/SKILL.md) before HTML or CSS.
2. **Design and build**: Apply `~/.agents/DESIGN.md` tokens with real visuals.
   - Opt-in: project-scoped Google Design or Stitch MCP via [mcp-setup](../../agent-harnesses/references/mcp-setup.md) for Material Symbols, M3 palettes, or prototypes.
3. **Browser render verify**: Capture `1440x900` and `390x844` via [playwright](playwright.md) or [chrome-devtools](chrome-devtools.md) and inspect pixels directly.
4. **Dual cold-reader gate**: Run `fmind-review-uiux` on captures and templates plus `fmind-review-human` on visible copy, fixing every `P0` and `P1` before delivery.

## Visual Anti-Patterns

- **Uniform bold or nested borders**: Setting everything in `700` bold flattens hierarchy, and nesting bordered cards adds noise without clarity.
- **Placeholder boxes or slop**: Grey text rectangles, gaps `<= 48px`, paragraphs `> 70ch`, neon gradients, glowing blobs, or 6-card icon rows erode trust.
