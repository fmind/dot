# Page Patterns, AI UX, and Anti-Patterns

Concrete page-section patterns, component craft, AI UX guidance, and visual anti-patterns paired with [ui-design](GUIDE.md).

## Seven-Beat Marketing Page Rhythm

### Above the fold and proof

- **Calm sticky header (`64px` to `72px`)**: Place the brand mark left, 3 to 5 concise links next, and one primary pill CTA plus one quiet secondary link right on `#FFFFFF` with a subtle scroll hairline.
- **Focused hero**: Use either an asymmetric 5/7 split with a short headline, one-sentence value proposition, one primary pill CTA, one tonal or ghost secondary action, and a floating `24px`-rounded product showcase.
- Or use a centered display headline within `780px` over a wide product frame.
- **Proof strip**: Show monochrome partner or platform logos or 3 concise metrics separated by whitespace instead of boxed grey tiles.

### Storytelling, pricing, FAQ, and closing

- **Alternating stories and bento**: Alternate 5/7 visual and copy rows or use 2 to 3 large `24px`-rounded tonal cards on `#F8F9FA` or a pale brand tint.
- Pair one short title, two lines of benefit copy, and one focused visual crop.
- **Transparent pricing**: Limit visible tiers to 3 with subtle highlight on the recommended tier, tabular figures, 3 to 5 concise bullets, and an optional pill billing toggle.
- **Hairline FAQ**: Stack native `<details>` items separated by `1px #DADCE0` dividers inside a `768px` to `840px` column without outer box nesting.
- **Closing CTA band and footer**: End with one rounded `24px` to `32px` pale brand tint CTA section above a quiet `#F8F9FA` footer.

## Component and AI UX Craft

### Buttons, visuals, and responsive grids

- **Button hierarchy**: Keep one solid pill primary button at `min-h-[44px]`, `px-6`, and Medium `500`.
- Subordinate secondary actions with a tonal `#E8F0FE` or `#F1F3F4` pill or subtle `#DADCE0` hairline, and use arrow text links for tertiary paths.
- **Show, do not tell visuals**: Highlight one crisp UI crop, custom vector diagram, or purposeful editorial illustration inside a generously padded tonal stage.
- Avoid shrinking full busy screens or using plain text rectangles.
- **Intrinsic responsive layout**: Pair CSS Grid for page macro layout with Flexbox for components, `@container` queries for portable cards, and `aspect-ratio` for zero CLS.
- Keep DOM order matching visual and keyboard order per [web.dev Learn Design](https://web.dev/learn/design).

### AI-specific UX

- **Calibrate trust clearly**: Label deterministic checks separately from AI-generated summaries or recommendations and show underlying evidence inline per [People + AI Guidebook](https://pair.withgoogle.com/guidebook/).
- **Graceful failure and override**: Provide plain-language inline recovery, preserve user input on error, and keep human confirmation or undo in front of external or destructive actions.
- **Progressive disclosure**: Keep primary controls limited to 1 to 3 inputs and place raw prompts, diagnostics, or advanced knobs inside `<details>` or a secondary inspector.

## Visual Anti-Patterns to Reject

### Layout and typography traps

- **Uniform bold shouting**: Setting headings, badges, buttons, and labels all in `700` bold flattens hierarchy and makes pages look like wireframes.
- **Nested borders**: Wrapping bordered cards inside bordered containers or placing heavy `#595D62` outlines on marketing panels adds visual noise without aiding comprehension.
- **Placeholder text boxes**: Filling feature grids with plain grey rectangles containing tool or product names instead of real icons or visual proof weakens credibility.
- **Cramped rhythm or generic slop**: Shipping tight section gaps of `48px` or less, full-width paragraphs beyond `70ch`, gratuitous dark neon gradients, glowing blobs, or repetitive 6-card icon rows fails visual craft.
