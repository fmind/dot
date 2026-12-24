# Web Copywriting, One-Shot Workflow, and Stitch MCP

Keep public website copy as clean and calm as the layout by pairing [ui-design](GUIDE.md) and [patterns](patterns.md) with [humanize](../../../humanize/SKILL.md).

## Prompt-to-Copy Firewall

### Never dump private briefs on screen

- **Translate persona labels into outcomes**: Never repeat targeting terms like "for small businesses without an IT team" or "regulated professions under NDA" in public heroes.
- Speak directly to the result the visitor wants.
- **Strip meta-language and fluff**: Remove style words like "calm" or "Google-inspired", internal tier codes, engineering plumbing, and hype words like "seamless", "next-level", or "revolutionary".
- **Match Google Workspace cadence**: Use an active verb plus a concrete object on CTAs such as "Get started", "Check my site", or "View sample report", with short present-tense sentences and concrete examples.

### Editorial triage by page zone

- **Hero (`0` to `5` seconds)**: Limit to one 3-to-8 word outcome headline, one clarifying sentence under 22 words, one verb-led primary CTA, and one quiet secondary link. Keep VAT rules, NDA clauses, and warnings out.
- **Feature cards and bento**: Pair one 3-to-6 word benefit title with 1 to 2 lines of concrete proof and one focused visual crop.
- **Pricing**: Show the headline price, 3 to 5 outcome bullets, and one subtle link to `/terms` for tax or reverse-charge rules.
- **FAQ, legal, and privacy**: Route NDA policies, licensing caveats, data-residency clauses, and security reminders like "never email passwords" into `<details>` or dedicated legal pages.

## Four-Pass Autonomous Site Workflow

### Achieve one-shot quality through internal gates

- **Pass 1 (Copy and IA freeze)**: Draft a short section map with exact headlines, CTAs, and constraints routed to FAQ or legal, filtered through this firewall and [humanize](../../../humanize/SKILL.md), before authoring HTML or CSS.
- **Pass 2 (Design and build)**: Apply [ui-design](GUIDE.md) and [patterns](patterns.md) with `DESIGN.md` tokens, supplying real cropped UI visuals, icons, or generated illustrations instead of grey text boxes.
- **Pass 3 (Browser render verify)**: Capture desktop `1440x900` and mobile `390x844` via [playwright](../playwright.md) or [chrome-devtools](../chrome-devtools.md) and inspect the pixels directly.
- **Pass 4 (Dual cold-reader gate)**: Run `fmind-review-uiux` on captures plus templates and `fmind-review-human` on extracted visible copy as a cold visitor, fixing every `P0` and `P1` issue before handing off.

## Design Intelligence and Prototyping

### Optional remote Google MCP tools

- Use [design-mcp](../design-mcp.md) to fetch Material Symbols icons or client Material 3 palettes via **Google Design MCP** (zero auth).
- Explore `DESIGN.md`-backed screen variants via **Google Stitch MCP** (`STITCH_API_KEY` via `dot secret`).
- Skip Stitch when iterating directly in `templ` or Tailwind with the four-pass workflow above.
