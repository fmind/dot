---
name: charts
description: "Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG."
---

# Quantitative Data Charts

Render reproducible comparison, FinOps, and evaluation charts directly from code with Altair or Matplotlib using honest scales and zero browser dependencies.

Delegate format selection to [diagrams as code](../SKILL.md).

## Tool selection

- **Default (Altair + vl-convert-python)**: Add `altair` and `vl-convert-python` for static PNG and SVG exports without a browser.
- **Editorial or dense diagnostics (Matplotlib)**: Add `matplotlib` with headless `matplotlib.use("Agg")` for Google Sans typography, custom baseline callouts, or engineering distributions.
- **Keep code beside exports**: Commit the generating `.py` script with pinned inputs or seed next to static `.png` and `.svg` outputs for reproducibility.

```bash
# Optional ephemeral Altair run without modifying project deps:
UV_MALWARE_CHECK=1 uv run --no-project --preview-features malware-check --exclude-newer '2 days' --with altair --with vl-convert-python plot.py
```

## Workflow

### 1. Plot only comparative value with honest editorial defaults

- Draw charts only when comparing against a baseline, target, or alternative, skipping standalone single-system charts.
- Default to sorted horizontal bars (or clean single-metric lines) starting at zero with `#E8EAED` gridlines, a dashed baseline, `#174EA6` winner highlight, muted gray peers, and `#0D652D` delta labels.
- Stamp `[DRAFT]` in the chart title or corner on unverified draft charts, and place sample size, units, and direction (*"lower is better"*) in one quiet bottom note.

### 2. Keep statistical complexity opt-in and palettes CVD-safe

- Reserve error bars, confidence intervals, whisker overlays, and small multiples for engineering or statistical evaluations rather than leadership charts.
- Keep zero baselines, avoid dual Y-axes and pies with more than 3 slices, and cap single panels at 6 series.
- Apply the client palette when provided (never mix brands), else use `~/.agents/DESIGN.md` categorical order (`#174EA6`, `#00636D`, `#934900`, `#681DA8`).
- Reserve `#0D652D` (gain) and `#A50E0E` (loss) for semantic deltas, pair color with direct labels or dashes, and use sequential scales (`viridis`, `cividis`), never `jet` or rainbow.

### 3. Export readable light-safe assets and verify

- Set an explicit `#FFFFFF` background so dark text stays visible on dark viewers, and remove top and right spines.
- Keep text >= 10pt for docs and 15 to 18pt for full-width slide charts with >= 4.5:1 contrast.
- Export Retina PNG (`ppi=192` to `300`) or vector SVG (`plt.rcParams["svg.fonttype"] = "none"`), then inspect every output for clipped titles, overlapping labels, and exact numeric parity.

```python
# Altair static export without a browser
chart.properties(background="#FFFFFF").save("out.png", ppi=192)
chart.properties(background="#FFFFFF").save("out.svg")
```

## Gotchas

- **Default Altair 5,000-row cap**: Pre-aggregate in [polars](../../mlops/references/polars.md) or [sql](../../sql/SKILL.md) instead of embedding raw tables into Vega-Lite JSON.
- **Colliding long category labels**: Switch to horizontal bars rather than rotated 45-degree X-axis labels, and pass `bbox_inches="tight"` with `pad_inches=0.15` in Matplotlib.
- **Misleading log scales**: Annotate log ticks clearly and explain why multiplicative spread warrants log scaling.

## Documentation

- [Altair docs](https://altair-viz.github.io/)
- [vl-convert](https://github.com/vega/vl-convert)
- [Matplotlib](https://matplotlib.org/stable/)
- [fmind/theme DESIGN.md](https://github.com/fmind/theme/blob/main/DESIGN.md)
- [mlops/training](../../mlops/references/training/GUIDE.md)
- [humanize](../../humanize/SKILL.md)
- [finops](../../estimate/references/finops.md)
