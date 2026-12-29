---
name: charts
description: "Plot quantitative data charts with Altair/vl-convert and Matplotlib: honest scales, CVD palettes, PNG/SVG."
---

# Quantitative Data Charts

Render reproducible comparison, FinOps, and evaluation charts from code using Altair or Matplotlib without browser dependencies.

## Tool selection

- **Default (Altair + vl-convert-python)**: Add `altair` and `vl-convert-python` for static PNG and SVG exports without a browser.
- **Editorial or dense diagnostics (Matplotlib)**: Use headless `matplotlib.use("Agg")` for Google Sans typography, custom baseline callouts, or distributions.
- **Reproducible sources**: Commit the generating `.py` script with pinned inputs or seed beside static `.png` and `.svg` outputs.

```bash
# Optional ephemeral Altair run without modifying project deps:
UV_MALWARE_CHECK=1 uv run --no-project --preview-features malware-check --exclude-newer '2 days' --with altair --with vl-convert-python plot.py
```

## Workflow

### 1. Plot comparative value with honest defaults

- Draw charts only against a baseline, target, or alternative, skipping standalone single-system views.
- Default to sorted horizontal bars starting at zero with `#E8EAED` gridlines, a dashed baseline, winner highlight, muted peers, and delta labels.
- Stamp `[DRAFT]` on unverified draft charts, and place sample size, units, and direction (*"lower is better"*) in one quiet bottom note.
- Apply client colors (never mix), else use `~/.agents/DESIGN.md` categorical and gain/loss roles with direct labels or dashes (never `jet` or rainbow).

### 2. Export light-safe assets and verify

- Set an explicit `#FFFFFF` background so dark text stays readable on dark viewers, and drop top and right spines.
- Keep text >= 10pt in docs and 15 to 18pt on full-width slides with >= 4.5:1 contrast.
- Export Retina PNG (`ppi=192` to `300`) or vector SVG (`plt.rcParams["svg.fonttype"] = "none"`), then inspect outputs for clipping, overlaps, and exact numeric parity.

```python
# Altair static export without a browser
chart.properties(background="#FFFFFF").save("out.png", ppi=192)
chart.properties(background="#FFFFFF").save("out.svg")
```

## Gotchas

- **Default Altair 5,000-row cap**: Pre-aggregate in [polars](../../mlops/references/polars.md) or [sql](../../sql/SKILL.md) instead of embedding raw tables into Vega-Lite JSON.
- **Colliding category labels**: Switch to horizontal bars instead of 45-degree X-axis labels, and pass `bbox_inches="tight"` with `pad_inches=0.15` in Matplotlib.
- **Log scales and stats**: Annotate log ticks with rationale, and keep error bars, CIs, and small multiples for technical reviews rather than exec slides.
- **Domain pairings**: Route evaluation runs to [mlops/training](../../mlops/references/training/GUIDE.md) and cost math to [finops](../../estimate/references/finops.md).
