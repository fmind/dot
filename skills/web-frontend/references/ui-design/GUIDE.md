---
name: ui-design
description: "Design Google-inspired calm, high-clarity websites: surface modes, typography scale, tonal layers, spacing rhythm, and visual craft."
---

# UI Design Craft

Design calm, luminous, high-clarity web interfaces inspired by Google Workspace and Material Design 3.

Pair this guide with `~/.agents/DESIGN.md` for Fmind tokens, or with the customer's design system on client work, never mixing brands.

## Surface Modes

### Pick layout mode before styling

- **Marketing and product sites**: Use a wide `1200px` to `1440px` outer rhythm with alternating full-bleed tonal bands, editorial type contrast, and focused product visuals.
- **Focused web apps and tools**: Use a `768px` single workspace or `1152px` two-pane layout per `~/.agents/DESIGN.md` with minimal chrome and inline states.
- **Brand override boundary**: Apply these composition rules to Fmind tokens on personal work and to client palettes on customer projects without leaking Fmind colors.

## Visual Benchmarks

![Google-inspired product landing benchmark](../../assets/google-style-landing.webp)

_Wide airy hero, cobalt pill CTA, pale ice-blue showcase stage, and borderless `#F8F9FA` feature cards._

![Before and after visual craft comparison](../../assets/before-after-craft.webp)

_Moving from heavy nested borders and all-bold headings to calm tonal surfaces and clear scale hierarchy._

![Typography, surface, shape, and 7-beat layout anatomy](../../assets/surface-rhythm-anatomy.webp)

_Reference tokens for weights, tonal surfaces, corner radii, pill button hierarchy, and page rhythm._

## Typography and Scale

### Weight discipline and M3 roles

- Lead with Regular `400` and Medium `500` weights for headings, navigation, labels, and buttons instead of setting every element in bold `700`.
- Separate the five Material 3 roles cleanly across Display at `clamp(2.25rem, 4.5vw, 3.5rem)`, Headline at `28px` to `36px`, and Title at `20px` to `22px`.
- Keep Body at `16px` to `18px` and sentence-case Label at `12px` to `14px`.
- Reserve bold `700` sparingly for short brand anchors or key metrics, matching [M3 Type Scale](https://m3.material.io/styles/typography/type-scale-tokens).

### Readability and micro-copy

- Pair tight display leading of `1.12` to `1.2` and slight negative tracking of `-0.02em` to `-0.03em` with relaxed unitless body leading of `1.55` to `1.65` per [Google Fonts Knowledge](https://fonts.google.com/knowledge).
- Constrain prose lines to `45` to `70ch`, apply `text-wrap: balance` on headlines, and keep headings to 3 to 8 benefit-focused words.

## Surfaces, Borders, Shapes, and Motion

### Tonal layering over box borders

- Separate content groups with generous vertical rhythm of `80px` to `120px` on desktop and `56px` to `72px` on mobile.
- Pair that with soft surface stepping across `#FFFFFF`, `#F8F9FA`, `#F1F3F4`, and pale brand wash `#E8F0FE` or `#D2E3FC`.
- Split border roles per [M3 Color Roles](https://m3.material.io/styles/color/roles): use hairline `#DADCE0` for quiet dividers or cards, and reserve dark control outlines like `#595D62` strictly for interactive form fields.
- Avoid nesting bordered cards inside bordered containers.

### Shapes, elevation, and motion

- Follow one radius ladder: `8px` for inputs and menus, `16px` for compact tiles, `24px` for feature cards and showcases, and `9999px` for pill buttons and chips.
- Keep resting cards flat unless a brand guide requires strict flatness.
- Reserve whisper-soft elevation `0 1px 3px rgb(60 64 67 / 12%), 0 8px 24px rgb(60 64 67 / 8%)` for floating product showcases, scrolled headers, and popovers.
- Animate interactive state changes subtly using `150ms` to `250ms cubic-bezier(0.2, 0, 0, 1)` and honor `prefers-reduced-motion: reduce`.

## Page Patterns and Anti-Patterns

- Read [patterns](patterns.md) for the seven-beat marketing page arc, button and visual craft checklist, Google PAIR AI UX rules, and visual anti-patterns.
- Read [copy](copy.md) for the Prompt-to-Copy Firewall, editorial triage by page zone, the four-pass autonomous site workflow, and optional Google Stitch MCP prototyping.

## Documentation

- [Material Design 3](https://m3.material.io/)
- [Google Workspace](https://workspace.google.com/)
- [Google Fonts Knowledge](https://fonts.google.com/knowledge)
- [web.dev Learn Design](https://web.dev/learn/design)
- [People + AI Guidebook](https://pair.withgoogle.com/guidebook/)
- [Google Labs DESIGN.md](https://github.com/google-labs-code/design.md)
