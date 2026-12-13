---
name: charts
description: "Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG."
---

# Quantitative Data Charts

Render reproducible comparison, FinOps, and evaluation charts directly from code (`Altair` or `Matplotlib`) with honest scales, calm editorial styling, and zero browser dependencies. [Diagrams as code](../SKILL.md) owns format selection, and [write/typst-deck](../../write/references/typst-deck/references/charts-and-diagrams.md) `bar-panel` handles simple deck comparisons.

## Tool Selection

- **Default (`Altair` + `vl-convert-python`)**: Add `altair` and `vl-convert-python` (or run `UV_MALWARE_CHECK=1 uv run --preview-features malware-check --no-project --with altair --with vl-convert-python`) for static PNG and SVG exports without a browser.
- **Custom editorial or dense diagnostics (`Matplotlib`)**: Add `matplotlib` (`matplotlib.use("Agg")` headless) for publication Google Sans typography, custom baseline callouts, or opt-in engineering distributions.
- **Keep code beside exports**: Commit the generating `.py` script (plus pinned inputs or seed) next to static `.png` and `.svg` outputs so numbers stay reproducible and auditable.

## Workflow

### 1. Plot only comparative value with honest editorial defaults

- Draw charts only when comparing against a baseline, target, or alternative (skip standalone single-system charts).
- Default to sorted horizontal bars (or clean single-metric lines) starting at zero, light gridlines (`#E8EAED`), a dashed baseline, `#174EA6` winner highlight (muted gray peers), and direct value plus delta labels (`€520 (-71%)` in `#0D652D`).
- Stamp `[DRAFT]` in the chart title or corner on unverified `/draft` charts, and place sample size, units, and direction (*"lower is better"*) in one quiet bottom note.

### 2. Keep statistical complexity opt-in and palettes CVD-safe

- Avoid multi-panel whisker or median-to-P95 overlays on leadership charts, reserving error bars, confidence intervals, or small multiples for engineering or statistical evaluations. Keep zero baselines, avoid dual Y-axes and `> 3`-slice pies, and cap single panels at `<= 6` series.
- Apply the client palette when provided (never mix brands), else use `~/.agents/DESIGN.md` categorical order (`#174EA6`, `#00636D`, `#934900`, `#681DA8`). Reserve `#0D652D` (gain) and `#A50E0E` (loss) for semantic deltas, pair color with direct labels or dashes, and use perceptually uniform sequential scales (`viridis`, `cividis`), never `jet` or rainbow.

### 3. Export readable light-safe assets and verify

- Set an explicit `#FFFFFF` background (dark text vanishes on transparent dark viewers), remove top and right spines, keep text `>= 10pt` for docs and `15` to `18pt` for full-width slide charts with `>= 4.5:1` contrast, and export Retina PNG (`ppi=192` to `300`) or vector SVG (`plt.rcParams["svg.fonttype"] = "none"`).
- Inspect every rendered PNG or SVG directly for clipped titles, overlapping labels, and exact numeric parity with surrounding prose and tables.

```python
# Altair static export without a browser
chart.properties(background="#FFFFFF").save("out.png", ppi=192)
chart.properties(background="#FFFFFF").save("out.svg")
```

## Gotchas

- **Default Altair 5,000-row cap**: Pre-aggregate in [polars](../../mlops/references/polars.md) or [sql](../../sql/SKILL.md) before plotting instead of embedding raw tables into Vega-Lite JSON.
- **Unquoted or colliding long category labels**: Switch to horizontal bars rather than rotated 45° X-axis labels, and reserve explicit padding (`bbox_inches="tight"`, `pad_inches=0.15` in Matplotlib).
- **Misleading log scales**: Annotate log ticks clearly and explain why multiplicative spread warrants log scaling.

## Documentation

- [Altair docs](https://altair-viz.github.io/)
- [vl-convert](https://github.com/vega/vl-convert)
- [Matplotlib](https://matplotlib.org/stable/)
- [fmind/theme DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- Companion skills: [mlops/training](../../mlops/references/training.md), [write/typst-deck](../../write/references/typst-deck/GUIDE.md), [humanize](../../humanize/SKILL.md), [finops](../../finops/SKILL.md).
