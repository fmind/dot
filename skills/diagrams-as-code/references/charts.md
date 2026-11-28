---
name: charts
description: "Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG."
---

# Quantitative Data Charts

Render reproducible comparison, FinOps, and evaluation charts directly from code (`Altair` or `Matplotlib`) with honest scales, calm editorial styling, and zero browser dependencies. [Diagrams as code](../SKILL.md) owns format selection (use [write/typst-deck](../../write/references/typst-deck/references/charts-and-diagrams.md) `bar-panel` for simple deck comparisons).

## Tool Selection

- **Default (`Altair` + `vl-convert-python`)**: add `altair>=6.3.0` and `vl-convert-python` (or run via ephemeral `uv run --no-project --with altair --with vl-convert-python`) for clean bar/line comparisons exported statically to PNG/SVG without a headless browser.
- **Custom editorial or dense diagnostics (`Matplotlib`)**: add `matplotlib>=3.11.2` (`matplotlib.use("Agg")` headless) for publication Google Sans typography, custom baseline callouts, or opt-in engineering distributions.
- **Keep code beside exports**: commit the generating `.py` script (and pinned inputs or seed) next to static `.png`/`.svg` outputs so numbers stay reproducible and auditable.

## Visual & Statistical Rules

1. **Editorial default and comparative value**: draw charts only when comparing against a baseline, target, or alternative (skip standalone single-system benchmark charts that compare against nothing). Use sorted horizontal bars (or clean single-metric lines) starting at zero, light axis scale and subtle gridlines (`#E8EAED`), a dashed reference baseline line when comparing against current state, `#174EA6` highlight on the recommended winner (muted gray on comparison bars), and direct value plus percentage delta labels (such as `€520 (-71%)` in `#0D652D`). Stamp `[DRAFT]` in the chart title or corner on unverified `/draft` charts so reviewers know numbers still need confirmation, and put sample size, units, and direction (*"lower is better"*) in one quiet bottom note.
1. **Keep statistical complexity opt-in**: avoid confusing multi-panel whisker or median-to-P95 overlays on general colleague and leadership charts. Add error bars, confidence intervals, or faceted small multiples only when explicitly presenting engineering or statistical evaluations (always keep zero baselines, avoid dual Y-axes and `> 3`-slice pies, and cap single panels at `<= 6` series).
1. **Brand and CVD-safe palettes**: apply the client palette when provided (never mix brands), else follow `~/.agents/DESIGN.md` categorical order: primary `#174EA6`, info `#00636D`, warning `#934900`, type `#681DA8`. Reserve `#0D652D` (gain) and `#A50E0E` (loss) for semantic deltas, pair color with direct labels or dashes, and use perceptually uniform sequential scales (`viridis`, `cividis`), never `jet` or rainbow.
1. **Readable exports on every theme**: set an explicit `#FFFFFF` canvas background (transparent dark text vanishes in dark viewers), remove top and right spines, keep plot text `>= 10pt` for docs and `15` to `18pt` for full-width slide charts with `>= 4.5:1` contrast, and export Retina PNG (`ppi=192` to `300`) or vector SVG (`plt.rcParams["svg.fonttype"] = "none"`):

   ```python
   # Altair static export without a browser
   chart.properties(background="#FFFFFF").save("out.png", ppi=192)
   chart.properties(background="#FFFFFF").save("out.svg")
   ```

1. **Verify visually and numerically**: inspect every rendered PNG/SVG directly for clipped titles, overlapping labels, and exact numeric parity with surrounding prose and tables.

## Gotchas

- **Default `Altair` 5,000-row cap**: pre-aggregate in [polars](../../mlops/references/polars.md) or [sql](../../sql/SKILL.md) before plotting instead of embedding raw tables into Vega-Lite JSON.
- **Unquoted or colliding long category labels**: switch to horizontal bars rather than rotated 45° X-axis labels, and reserve explicit padding (`bbox_inches="tight"`, `pad_inches=0.15` in Matplotlib).
- **Misleading log scales**: annotate log ticks clearly and explain why multiplicative spread warrants log scaling.

## Documentation

- [Altair docs](https://altair-viz.github.io/), [vl-convert](https://github.com/vega/vl-convert), [Matplotlib](https://matplotlib.org/stable/), [fmind/theme DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- Companions: [mlops/training](../../mlops/references/training.md), [write/typst-deck](../../write/references/typst-deck/GUIDE.md), [humanize](../../humanize/SKILL.md), [finops](../../finops/SKILL.md).
