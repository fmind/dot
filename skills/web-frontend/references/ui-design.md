---
name: ui-design
description: "Design calm, high-clarity websites: surface modes, copy firewall, page patterns, and AI UX."
---

# UI Design Craft

Design calm, luminous, high-clarity web interfaces inspired by Google Workspace and Material Design 3 ([M3](https://m3.material.io/)).

Apply `~/.agents/DESIGN.md` for all colors, typography scales, weights, spacing, button hierarchy, elevation, and visual anti-patterns (or the customer's design system on client work, never mixing brands).

## Layout & motion deltas

- **Surface mode**: Choose marketing bands, a single workspace, or a two-pane workspace using `~/.agents/DESIGN.md` widths, radii, and stepped tonal surfaces.
- **Readability**: Keep display leading `1.12` to `1.2` with tracking `-0.02em` to `-0.03em`, body leading `1.55` to `1.65`, `45` to `70ch`, and `text-wrap: balance`.
- **Motion**: Animate interactive state shifts with `150` to `250ms cubic-bezier(0.2, 0, 0, 1)` and honor `prefers-reduced-motion: reduce`.

## Prompt-to-copy firewall

Pair visible copy with [humanize](../../humanize/SKILL.md), keeping targeting briefs and legal friction off landing surfaces.

- **Persona Firewall**: Never repeat brief labels like "for teams without IT" or "under NDA" in public heroes, and strip meta-language ("calm") and hype.
- **Hero (`0` to `5s`)**: Keep one 3-to-8 word headline, one sentence under 22 words, one verb-led primary CTA, and one quiet secondary link, leaving VAT, NDA, and warnings out.
- **Cards and pricing**: Pair 3-to-6 word benefit titles with 1 to 2 lines of proof and a visual crop, showing headline price, 3 to 5 bullets, and one `/terms` link on pricing cards.
- **FAQ, legal, and privacy**: Route NDA clauses, licensing caveats, residency rules, and security reminders into `<details>` or dedicated legal pages.

## Page patterns & AI UX

- **Landing header & proof**: Pair a sticky header (`64` to `72px`, 3 to 5 links, one primary CTA), a focused hero (5/7 split or centered frame), and a monochrome proof strip.
- **Landing body & close**: Follow with alternating 5/7 stories or 2 to 3 tonal cards, up to 3 pricing tiers (`tabular-nums`), a hairline `<details>` FAQ, a tint CTA, and a quiet footer.
- **Show, do not tell**: Frame crisp UI crops, vector diagrams, or real icons on padded tonal stages instead of grey placeholder rectangles or shrunk full screens.
- **Responsive baseline**: Pair CSS Grid, Flexbox, `@container` queries, and `aspect-ratio` for zero CLS while keeping DOM order matched to visual and keyboard order.
- **AI UX ([PAIR](https://pair.withgoogle.com/guidebook/))**: Separate deterministic checks from AI summaries with inline evidence, preserve user input with plain-language recovery, and confirm or undo before destructive actions.

## Autonomous site workflow (greenfield marketing sites)

1. **Copy and IA freeze**: Draft the section map, exact headlines, CTAs, and FAQ/legal triage through this firewall and [humanize](../../humanize/SKILL.md) before HTML or CSS.
1. **Design and build**: Apply `~/.agents/DESIGN.md` tokens with real visuals (opt-in project-scoped Google Design or Stitch MCP via [mcp-setup](../../agent-harnesses/references/mcp-setup.md) for Material Symbols, M3 palettes, or prototypes).
1. **Browser render verify & gated review**: Inspect desktop/mobile renders, reserving the dual `fmind-review-uiux`/`fmind-review-human` gate for launches, major overhauls, or explicit asks per [web-frontend](../SKILL.md#2-verify-live-in-a-real-browser).
