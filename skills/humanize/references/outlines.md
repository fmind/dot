# Outlines and Reader Lenses

Default to a busy colleague or leader lens per [humanize](../SKILL.md) and imitate the rhythm in [examples](examples.md): short 1 to 2 sentence paragraphs separated by blank lines, light bullets, zero status emojis, zero middot metadata strips, zero em dashes, and zero prose backticks.

## Messages & Short Updates

### Chat message

Target `<= 60` to `80` words. Open with 1 to 2 plain sentences, list 3 short bullets when structured points help, and close with one clear ask. Put extra numbers, caveats, and source links in a **thread reply** so the main message stays light.

### Email

Target `<= 120` to `160` words (`~100` words for replies). Open gently in 1 to 2 plain sentences with business context and a human name (such as `(Log4Shell)`) instead of an abrupt cold ask or raw CVE code. Use short paragraphs with restrained bold + purposeful color on 1 to 2 key topic leads (for example customer impact and **Decision needed**) plus a bold **Next update** line. Skip low-level _How it works_ mechanics for leadership; when technical scope or raw IDs help, put them in a compact **Technical details** table below a clean horizontal divider (`<hr>`). Avoid fake HTML banners, doc-style headings, Q&A framing, rainbow colors, or operational dashboard tables.

### Status update

1. **Headline**: state clearly whether the work is on track, facing a trade-off, or blocked in plain words (no colored circle emojis).
1. **Key impact**: 2 to 3 short bullets highlighting concrete progress or numbers against baseline with inline links.
1. **Next step or help needed**: exact ask, owner, and target date.

### PR description

Lead with user or operator effect and keep technical identifiers in a bottom table:

1. **Summary**: 1 to 2 plain sentences on what changes and why (add a visual for UI or architecture changes).
1. **Verification**: native GitHub checklist (`- [x] ...`) listing exact checks, replay figures, and edge cases.
1. **Technical details**: compact 2-column table below prose holding service names, flags, and rollback steps (fold raw logs into `<details>` only when needed).

## Docs, Briefs & Reports

### Colleague technical note (default `~140` to `220` words)

1. **Plain opening**: 1 to 2 short paragraphs stating what changes and why it matters.
1. **Key takeaways**: 3 to 4 crisp bullets in plain English.
1. **Technical details (optional bottom table)**: compact 2 to 3 column table holding service names, config flags, paths, and exact metrics so the narrative above stays jargon-free.

### Executive brief or 1-pager (decision default `~120` to `250` words)

1. **Decision and timing**: 1 clear sentence naming the approval needed and deadline.
1. **Why now**: 1 short plain paragraph stating the outcome and 1 to 3 baseline-anchored figures.
1. **Options compared**: compact 3 to 4 column table highlighting the recommended option (skip heavy report chrome or unrequested metadata bars).
1. **Main risk and safeguard**: 1 to 2 plain sentences on the primary risk and mitigation, plus a clean link to full details.

### Deep-dive analysis, RFC, or audit report (opt-in only)

Add deeper structure only when explicitly requested:

1. **Recommendation**: 1 to 2 plain sentences, primary impact against baseline, and explicit decision scope.
1. **Findings or design**: conclusion-led headings, ultra-simple visuals, and concise technical tables.
1. **Risks and rollback**: failure modes, security or cost bounds, and what would reverse the decision.
1. **Next steps and sources**: sequenced owners and dates, followed by clickable primary sources (`<details>` or an annex for raw logs).

## Decks (4 to 10 Slides, Scaled to Evidence)

For big decks, start with a near-final `DRAFT`-stamped deck in [draft](../../draft/SKILL.md) before verifying claims, capturing real visuals, and removing `DRAFT` markers in [write/typst-deck](../../write/references/typst-deck/GUIDE.md) or [write/slides](../../write/references/slides/GUIDE.md) (never expand approved draft copy unless asked). Keep zero prose paragraphs on slides, use short 1 to 3 word bold blue titles plus a 1-line lead, keep footers minimal (`Title | Month Year` and `3 / 10`), place clickable _Source:_ links cleanly above footers, and keep public source context in speaker notes:

1. **Cover**: top blue accent bar, clean `DRAFT` pill top-right while drafting, bold blue title, concise plain subtitle, quiet author and date at bottom (no middots or variant tags).
1. **Impact and narrative variety**: mix centered soft pastel cards (`#CEEAD6`, `#D2E3FC`, `#F1F3F4`), crisp 1-sentence bullet slides, soft tonal tables (recommended row tinted green), and 2x2 grids so consecutive slides never feel repetitive.
1. **Charts and diagrams**: include real simple flow diagrams and large full-width charts (`15` to `18pt` labels, stamped `[DRAFT]` until verified) when they compare real options; reserve dashed placeholders strictly for external screenshots or live demos.
1. **Rollout and decision**: 3 soft tonal step tiles plus a clear decision ask paired with a prominent orange/red **Risk & safeguard** callout right below it.

## Reader Lenses

| Reader                | First question              | Highlight first                                            |
| :-------------------- | :-------------------------- | :--------------------------------------------------------- |
| Colleague, PM, or Ops | What changes and why?       | Plain mental model, 3 short bullets, practical ask         |
| Busy leader (default) | Take-home, impact, ask?     | Recommendation, 1 to 3 figures vs baseline, risk, date     |
| Security lead         | Data movement and controls? | Data location, access model, fallback and audit controls   |
| Finance or buyer      | Total cost and commitment?  | Annual range, savings vs baseline, lock-in and upkeep      |
| Tech lead (opt-in)    | Reliability and Day-2 ops?  | Plain flow plus bottom technical table, rollback, ops load |
