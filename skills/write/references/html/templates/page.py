#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.12"
# dependencies = [
#   "altair>=6.0.0",
#   "htpy>=25.0.0",
#   "vl-convert-python>=1.7.0",
# ]
# ///
"""Generate body, chart bundle, and inline JS fragments for dot tool html bundle."""

import argparse
import json
import re
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import altair as alt
import htpy as h
import vl_convert as vlc

THEME_PRIMARY = {"fmind": "#174EA6", "neutral": "#1F2937"}
_HEX_COLOR_RE = re.compile(r"^#[0-9A-Fa-f]{6}$")


@dataclass(slots=True, frozen=True)
class Workload:
    """One synthetic workload row comparing legacy and router monthly spend."""

    team: str
    workload: str
    legacy_eur: int
    router_eur: int


WORKLOADS: tuple[Workload, ...] = (
    Workload(team="Search", workload="Semantic reranker", legacy_eur=2400, router_eur=1480),
    Workload(team="Support", workload="Ticket triage", legacy_eur=1850, router_eur=1090),
    Workload(team="Ops", workload="Incident brief", legacy_eur=1220, router_eur=890),
)


def build_chart_spec(*, accent: str = THEME_PRIMARY["neutral"]) -> dict[str, Any]:
    """Return an interactive Altair bar chart spec with zero baseline."""
    rows = [
        {"team": w.team, "workload": w.workload, "mode": label, "spend_eur": spend}
        for w in WORKLOADS
        for label, spend in (("New router", w.router_eur), ("Legacy baseline", w.legacy_eur))
    ]
    team_dropdown = alt.binding_select(
        options=[None, "Search", "Support", "Ops"],
        labels=["All teams", "Search", "Support", "Ops"],
        name="Filter team: ",
    )
    team_select = alt.selection_point(fields=["team"], bind=team_dropdown)
    chart = (
        alt.Chart(
            alt.Data(values=rows),
            mark=alt.MarkDef(type="bar", cornerRadiusEnd=4),
            config=alt.Config(
                view=alt.ViewConfig(strokeWidth=0),
                axis=alt.AxisConfig(
                    labelColor="#202124", titleColor="#595D62", gridColor="#E8EAED", domainColor="#9AA0A6"
                ),
            ),
        )
        .encode(
            y=alt.Y("workload:N", title=None, sort="-x"),
            yOffset=alt.YOffset("mode:N", sort=["New router", "Legacy baseline"]),
            x=alt.X("spend_eur:Q", title="Monthly spend (EUR, lower is better)", scale=alt.Scale(domainMin=0)),
            color=alt.Color(
                "mode:N",
                title=None,
                scale=alt.Scale(domain=["New router", "Legacy baseline"], range=[accent, "#9AA0A6"]),
                legend=alt.Legend(orient="top"),
            ),
            tooltip=["workload:N", "team:N", "mode:N", alt.Tooltip("spend_eur:Q", format=",.0f")],
        )
        .add_params(team_select)
        .transform_filter(team_select)
        .properties(width="container", height=220, background="#FFFFFF")
    )
    return chart.to_dict()


def kpi_card(label: str, value: str, delta: str) -> h.Element:
    """Render one headline KPI card."""
    return h.div(class_="card bg-base-100 border border-base-300")[
        h.div(class_="card-body p-5 gap-2")[
            h.span(class_="text-xs font-semibold text-muted")[label],
            h.div(class_="flex items-baseline justify-between gap-2")[
                h.span(class_="text-3xl font-bold tabular-nums text-base-content")[value],
                h.span(class_="badge badge-success badge-sm rounded-full font-semibold")[delta],
            ],
        ]
    ]


def screen_badge(code: str, label: str) -> h.Element:
    """Render a screen identifier pill badge."""
    return h.span(class_="badge bg-selection text-primary border-0 rounded-full font-semibold px-3 py-2.5 text-xs")[
        f"[{code}] {label}"
    ]


def build_body() -> h.Element:
    """Build the sample interactive review page body."""
    total_router = sum(w.router_eur for w in WORKLOADS)
    total_legacy = sum(w.legacy_eur for w in WORKLOADS)
    delta_pct = round((total_router - total_legacy) / total_legacy * 100)
    return h.div(class_="min-h-screen bg-base-100 text-base-content")[
        h.header(class_="border-b border-base-300")[
            h.div(class_="max-w-[1152px] mx-auto px-6 py-4 flex flex-wrap items-center justify-between gap-4")[
                h.div[
                    h.h1(class_="text-base font-bold")["Q4 Router Review"],
                    h.p(class_="text-xs text-muted")["Synthetic interactive snapshot and clickable approval modal."],
                ],
                screen_badge("S1", "Overview"),
            ]
        ],
        h.main(class_="max-w-[1152px] mx-auto px-6 py-6 space-y-6")[
            h.div(class_="grid grid-cols-1 md:grid-cols-3 gap-4")[
                kpi_card("Monthly AI spend", f"€{total_router:,}", f"{delta_pct}% vs legacy"),
                kpi_card("Median latency", "420 ms", "-18% vs Q3"),
                kpi_card("Eval pass rate", "94.2%", "+3.1 pts"),
            ],
            h.div(class_="card bg-base-100 border border-base-300")[
                h.div(class_="card-body p-6 gap-3")[
                    h.h2(class_="text-base font-semibold")["Monthly spend by workload"],
                    h.div(id="altair-chart", class_="w-full min-h-[250px] overflow-x-auto"),
                ]
            ],
            h.div(class_="flex justify-end")[
                h.button(id="btn-approve", class_="btn btn-sm btn-primary rounded-full", type="button")[
                    "Approve rollout"
                ]
            ],
            h.dialog(id="approve-modal", class_="modal")[
                h.div(class_="modal-box bg-base-100 border border-base-300 rounded-2xl shadow-none space-y-4")[
                    h.h3(class_="text-lg font-semibold")["Confirm rollout approval"],
                    h.p(class_="text-sm text-muted")["Leave a Drive comment citing [S1] to record your sign-off."],
                    h.div(class_="modal-action mt-2")[
                        h.button(id="modal-close", class_="btn btn-sm btn-primary rounded-full", type="button")["Close"]
                    ],
                ]
            ],
        ],
    ]


def _escape_inline_script(text: str) -> str:
    return re.sub(r"</(script)", r"<\\/\1", text, flags=re.IGNORECASE).replace("<!--", r"<\!--")


def _write_safe(path: Path, content: str) -> None:
    if path.is_symlink():
        raise ValueError(f"Refusing to overwrite symlinked output: {path}")
    path.write_text(content, encoding="utf-8")


def build_app_js(spec: dict[str, Any]) -> str:
    """Emit the inline JavaScript snippet that renders the chart and modal."""
    spec_json = _escape_inline_script(json.dumps(spec).replace("</", "<\\/"))
    return (
        "(() => {\n"
        f"  const spec = {spec_json};\n"
        "  if (window.vegaEmbed) window.vegaEmbed('#altair-chart', spec, { actions: false, renderer: 'svg' });\n"
        "  const modal = document.getElementById('approve-modal');\n"
        "  document.getElementById('btn-approve').addEventListener('click', () => modal.showModal());\n"
        "  document.getElementById('modal-close').addEventListener('click', () => modal.close());\n"
        "})();\n"
    )


def _hex_color(value: str) -> str:
    if not _HEX_COLOR_RE.fullmatch(value):
        raise argparse.ArgumentTypeError("accent must be a 6-digit hex color such as #174EA6")
    return value


def main(argv: Sequence[str] | None = None) -> int:
    """Write body.html, head.html, and app.js fragments into the target directory."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("out_dir", nargs="?", type=Path, default=Path())
    parser.add_argument("--theme", choices=("fmind", "neutral"), default="neutral")
    parser.add_argument("--accent", type=_hex_color, help="Override primary bar hex color (e.g. client brand token)")
    args = parser.parse_args(argv)
    accent = args.accent or THEME_PRIMARY[args.theme]
    args.out_dir.mkdir(parents=True, exist_ok=True)
    _write_safe(args.out_dir / "body.html", str(build_body()))
    bundle = _escape_inline_script(vlc.javascript_bundle("window.vegaEmbed = vegaEmbed;"))
    _write_safe(args.out_dir / "head.html", f"<script>{bundle}</script>\n")
    _write_safe(args.out_dir / "app.js", build_app_js(build_chart_spec(accent=accent)))
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
