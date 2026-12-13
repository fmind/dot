# Charts, Diagrams, Branded Images, and Typst Escaping

Pure-Typst graphics compile to 2x Retina PNG (`--ppi 192`) or vector SVG without `@preview/...` packages or a headless browser. Keep each slide to **one focal visual**, zero prose paragraphs, and concise micro-phrases (`~35` to `75` visible words live, `~50` to `95` words async). Place verification caveats quietly at the bottom via `footer-note`, and mark closing appendix slides `appendix: true`.

## Reusable Slide & Brand Card Helpers (`@local/fmind:0.1.0`)

- **`tonal-card(label, value, detail, role: "selection")`** and **`step-tile(num, title, detail, role: "panel")`**: default borderless soft-pastel cards (`#CEEAD6`, `#D2E3FC`, `#F1F3F4`) for calm visual slides.
- **`brand-card(width: 640pt, margin: 16pt, fill: auto, palette: none)`**: page show-rule wrapper for standalone visual cards and figures so `width: 100%` and `1fr` never collapse to `0pt` on `width: auto` pages.
  - Start from [figure-card.typ](../templates/figure-card.typ), pass `width: 440pt` for Google Docs, and read active tokens inside `context` via `active-palette()`.
- **`hl(body, role: "warning-surface")`**: soft rounded highlight pill (`#FEEFC3`, `"selection"`, or `"success-surface"`) replacing prose backticks on metrics and asks.
- **`speaker-note(note)`**: attaches per-slide speaker notes (`str`) compiled invisibly and extracted via `typst eval` for `.pptx` and Google Slides.
- **`split-cards(...)`**, **`card(...)`**, **`callout(...)`**: calm semantic surfaces obeying active palette contrast (override `palette: "neutral"` or a custom dict on `fmind-deck`, `fmind-brief`, `fmind-diagram`, or `brand-card` for customer work).
- **`bar-panel(title, subtitle, rows)`**, **`stacked-bar-row`**, **`broken-bar-row`**: comparative horizontal charts respecting active palette order (pass semantic role strings like `"primary"`, `"muted"`, `"warning"` or explicit `rgb(...)`).
  - Size `right-width` wide enough (around 110 to 220 pt) so values stay single-line, and use `broken: true` for outliers.
- **`step-tile(num, title, detail)` + `flow-arrow(...)`**: palette-aware `#flow-arrow(step: 1, caption: "clone", length: 34pt, dir: ltr)` (`dir: ltr | rtl | ttb | btt`).

## Standalone Branded Images (`render` & `figures/*.typ`)

Start from [figure-card.typ](../templates/figure-card.typ) or place reusable visuals in `figures/*.typ` importing `#import "@local/fmind:0.1.0": *` (works offline in both `check --render-figures` and standalone `render figures/fig.typ` via `TYPST_PACKAGE_PATH` or auto-discovered `~/.agents/typst/packages`):

```bash
# Single standalone card or figures/*.typ (PNG at 192 PPI by default, or --format svg)
python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py render figures/fig.typ --json

# Render all figures/*.typ alongside a deck check
python3 -I ~/.agents/skills/write/references/typst-deck/scripts/build_typst_deck.py check deck.typ \
  --render-figures --figure-format png --ppi 192 --json
```

Choose `--format png` (192 PPI) for Google Docs, Gmail, social cards, and [write/slides](../../slides/GUIDE.md) embeds. Choose `--format svg` for HTML reports ([diagrams-as-code](../../../../diagrams-as-code/references/typst.md)).

## Typst Escaping Rules

Typst treats **content blocks (`[...]`)**, **string literals (`"..."`)**, and **inline code (`` `...` ``)** differently:

| Context         | Syntax           | Rule                                                                | Example                |
| :-------------- | :--------------- | :------------------------------------------------------------------ | :--------------------- |
| Inline raw code | `` `$100 ~5%` `` | Never escape `$`, `~`, or `*`. Use only for literal code.           | `` `mise run check` `` |
| String literal  | `"~5.81 $"`      | Never escape `$`, `~`, or `*`. Escape only `\"` or `\\`.            | `val-text: "~5.81 $"`  |
| Content block   | `[Cost: \~5 \$]` | Escape markup specials `\$`, `\*`, `\~`. Use single `*b*` for bold. | `[Cap: *\$200*]`       |

`build_typst_deck.py check` and `render` fail automatically on empty `*bold*` star warnings and missing fonts. Visually verify rendered PNGs for stray literal backslashes.

## Documentation

- [Typst visualize](https://typst.app/docs/reference/visualize/) · [Typst layout](https://typst.app/docs/reference/layout/) · [fmind/theme DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
