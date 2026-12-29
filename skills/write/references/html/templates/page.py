#!/usr/bin/env -S uv run --quiet --no-project --script
# /// script
# requires-python = ">=3.12"
# dependencies = [
#   "altair>=6.0.0",
#   "htpy>=25.0.0",
#   "vl-convert-python>=1.7.0",
# ]
# ///
"""Generate and bundle a single-file offline HTML deliverable with Tailwind + daisyUI."""

import argparse
import contextlib
import html
import json
import os
import re
import shutil
import subprocess
import sys
import tempfile
from collections.abc import Sequence
from dataclasses import dataclass
from pathlib import Path
from typing import Any

import altair as alt
import htpy as h
import vl_convert as vlc

DEFAULT_MAX_BYTES = 5_000_000
THEME_PRIMARY = {"fmind": "#174EA6", "neutral": "#1F2937"}
_HEX_COLOR_RE = re.compile(r"^#[0-9A-Fa-f]{6}$")
_THEME_PLUGIN_RE = re.compile(r"""@plugin\s+["']daisyui/theme["']""")
_THEME_NAME_RE = re.compile(r"""\bname\s*:\s*["']([A-Za-z0-9_-]+)["']""")

FMIND_FAVICON = (
    "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E"
    "%3Crect width='32' height='32' rx='8' fill='%23174ea6'/%3E"
    "%3Ctext x='16' y='21' text-anchor='middle' fill='%23ffffff' "
    "font-family='sans-serif' font-size='15' font-weight='700'%3EF%3C/text%3E%3C/svg%3E"
)
NEUTRAL_FAVICON = (
    "data:image/svg+xml,%3Csvg xmlns='http://www.w3.org/2000/svg' viewBox='0 0 32 32'%3E"
    "%3Crect width='32' height='32' rx='8' fill='%231f2937'/%3E"
    "%3Ccircle cx='16' cy='16' r='5' fill='%23ffffff'/%3E%3C/svg%3E"
)
NEUTRAL_THEME = """@theme {
  --color-canvas: #ffffff;
  --color-panel: #f3f4f6;
  --color-border: #9ca3af;
  --color-muted: #4b5563;
  --color-foreground: #111827;
  --color-primary: #1f2937;
  --color-focus: #374151;
  --color-selection: #e5e7eb;
  --color-error: #991b1b;
  --color-warning: #92400e;
  --color-success: #166534;
  --color-type: #4b5563;
  --color-information: #155e75;
}
@plugin "daisyui/theme" {
  name: "neutral";
  default: true;
  prefersdark: false;
  color-scheme: light;
  --color-base-100: #ffffff;
  --color-base-200: #f3f4f6;
  --color-base-300: #9ca3af;
  --color-base-content: #111827;
  --color-primary: #1f2937;
  --color-primary-content: #ffffff;
  --color-secondary: #4b5563;
  --color-secondary-content: #ffffff;
  --color-accent: #1f2937;
  --color-accent-content: #ffffff;
  --color-neutral: #111827;
  --color-neutral-content: #ffffff;
  --color-info: #155e75;
  --color-info-content: #ffffff;
  --color-success: #166534;
  --color-success-content: #ffffff;
  --color-warning: #92400e;
  --color-warning-content: #ffffff;
  --color-error: #991b1b;
  --color-error-content: #ffffff;
}
"""
BASE_RULES_FMIND = """
body { font-family: "Google Sans", system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
code, pre, .font-mono { font-family: "Google Sans Code", ui-monospace, SFMono-Regular, Menlo, monospace; }
"""
BASE_RULES_NEUTRAL = """
body { font-family: system-ui, -apple-system, BlinkMacSystemFont, "Segoe UI", sans-serif; }
code, pre, .font-mono { font-family: ui-monospace, SFMono-Regular, Menlo, monospace; }
"""
COMMON_CSS = """
@media (prefers-reduced-motion: reduce) {
  *, *::before, *::after { transition-duration: 0.01ms !important; animation-duration: 0.01ms !important; }
}
.vega-bindings { margin-top: 12px; font-size: 13px; color: var(--color-muted, #595d62); }
.vega-bindings select { margin-left: 8px; padding: 4px 10px; border: 1px solid var(--color-muted, #595d62); border-radius: 8px; }
"""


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


SYSTEM_SYMLINKS = frozenset({"/var", "/etc"})


def _is_system_symlink(parent: Path) -> bool:
    return str(parent) in SYSTEM_SYMLINKS or (
        sys.platform == "darwin" and parent.parent == Path("/") and parent.name == "tmp"
    )


def _check_no_symlink_ancestors(path: Path, label: str) -> None:
    normalized = Path(os.path.abspath(path))  # noqa: PTH100 - resolve() would follow symlinked ancestors
    for parent in normalized.parents:
        if _is_system_symlink(parent):
            break
        if parent.is_symlink():
            raise ValueError(f"Refusing symlinked {label} ancestor: {path}")


def _escape_inline(text: str, tag: str) -> str:
    return re.sub(rf"</({tag})", r"<\/\1", text, flags=re.IGNORECASE)


def _write_atomic(path: Path, content: str) -> None:
    _check_no_symlink_ancestors(path, "output")
    if path.is_symlink():
        raise ValueError(f"Refusing to overwrite symlinked output: {path}")
    path.parent.mkdir(parents=True, exist_ok=True)
    fd, tmp_name = tempfile.mkstemp(prefix=".html-", dir=path.parent)
    tmp_path = Path(tmp_name)
    try:
        with os.fdopen(fd, "w", encoding="utf-8") as fh:
            fh.write(content)
        tmp_path.chmod(0o600)
        tmp_path.replace(path)
    except Exception:
        with contextlib.suppress(OSError):
            tmp_path.unlink()
        raise


def _resolve_theme(theme: str, plugin_ref: str) -> tuple[str, str, str, str]:
    if theme == "fmind":
        base = Path.home() / ".agents" / "themes"
        tw_path, daisy_path = base / "tailwind" / "fmind.css", base / "daisyui" / "fmind.css"
        if not (tw_path.is_file() and daisy_path.is_file()):
            raise ValueError("fmind theme CSS missing under ~/.agents/themes; pass --theme neutral")
        daisy_css = daisy_path.read_text(encoding="utf-8")
        css = (
            tw_path.read_text(encoding="utf-8")
            + "\n"
            + (_THEME_PLUGIN_RE.sub(lambda _: plugin_ref, daisy_css) if plugin_ref else daisy_css)
        )
        return "fmind", css, BASE_RULES_FMIND, FMIND_FAVICON
    if theme == "neutral":
        css = _THEME_PLUGIN_RE.sub(lambda _: plugin_ref, NEUTRAL_THEME) if plugin_ref else NEUTRAL_THEME
        return "neutral", css, BASE_RULES_NEUTRAL, NEUTRAL_FAVICON
    custom = Path(theme)
    if custom.is_symlink() or not custom.is_file():
        raise ValueError(f"--theme must be 'fmind', 'neutral', or a regular CSS file: {theme}")
    raw = custom.read_text(encoding="utf-8")
    match = _THEME_NAME_RE.search(raw)
    name = str(match.group(1)) if match else "custom"
    return (
        name,
        (_THEME_PLUGIN_RE.sub(lambda _: plugin_ref, raw) if plugin_ref else raw),
        BASE_RULES_NEUTRAL,
        NEUTRAL_FAVICON,
    )


def _compile_tailwind(scan_paths: list[Path], theme: str, daisyui_dir: Path | None) -> tuple[str, str, str]:
    if daisyui_dir is not None:
        tw_bin = shutil.which("tailwindcss")
        if not tw_bin:
            raise ValueError("tailwindcss not found on PATH; omit --daisyui-dir with tailwindcss-extra")
        daisy_mjs, theme_mjs = daisyui_dir / "daisyui.mjs", daisyui_dir / "daisyui-theme.mjs"
        if not (daisy_mjs.is_file() and theme_mjs.is_file()) or daisy_mjs.is_symlink() or theme_mjs.is_symlink():
            raise ValueError(f"missing or invalid daisyUI plugins in {daisyui_dir}")
        daisy_ref = f"@plugin {json.dumps(daisy_mjs.resolve().as_posix())}"
        plugin_ref = f"@plugin {json.dumps(theme_mjs.resolve().as_posix())}"
    else:
        tw_bin = shutil.which("tailwindcss-extra")
        if not tw_bin:
            raise ValueError("tailwindcss-extra not found on PATH; pass --daisyui-dir with plain tailwindcss")
        daisy_ref, plugin_ref = '@plugin "daisyui"', ""
    theme_name, theme_css, font_rules, favicon = _resolve_theme(theme, plugin_ref)
    for scan in scan_paths:
        _check_no_symlink_ancestors(scan, "scan")
        if scan.is_symlink() or not scan.exists():
            raise ValueError(f"--scan path must exist and not be a symlink: {scan}")
    sources = "\n".join(f"@source {json.dumps(p.resolve().as_posix())};" for p in scan_paths)
    css_in = "\n".join(
        [
            '@import "tailwindcss" source(none);',
            sources,
            f"{daisy_ref} {{",
            "  themes: false;",
            "}",
            theme_css,
            font_rules,
            COMMON_CSS,
        ]
    )
    with tempfile.TemporaryDirectory(prefix="fmind-html-css-") as tmp:
        in_css, out_css = Path(tmp) / "input.css", Path(tmp) / "output.css"
        in_css.write_text(css_in, encoding="utf-8")
        res = subprocess.run(
            [tw_bin, "-i", str(in_css), "-o", str(out_css), "--minify"],
            stdin=subprocess.DEVNULL,
            capture_output=True,
            text=True,
            timeout=120,
            check=False,
        )
        if res.returncode != 0 or not out_css.is_file():
            tail = (res.stderr or res.stdout).strip().splitlines()[-1:] or ["tailwindcss failed"]
            raise RuntimeError(tail[0])
        return theme_name, out_css.read_text(encoding="utf-8"), favicon


def build_app_js(spec: dict[str, Any]) -> str:
    """Emit the inline JavaScript snippet that renders the chart and modal."""
    spec_json = json.dumps(spec).replace("<", r"\u003c")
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
    """Compile CSS and emit one self-contained offline HTML artifact."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("-o", "--output", type=Path, default=Path("artifact.html"), help="Output .html path")
    parser.add_argument("--title", default="Q4 Router Review", help="Document title")
    parser.add_argument("--lang", default="en", help="HTML lang attribute")
    parser.add_argument("--theme", default="neutral", help="'fmind', 'neutral', or custom CSS path")
    parser.add_argument("--accent", type=_hex_color, help="Override primary bar hex color")
    parser.add_argument("--scan", type=Path, action="append", default=[], help="Extra source file(s) for Tailwind")
    parser.add_argument("--daisyui-dir", type=Path, help="Directory holding daisyui.mjs and daisyui-theme.mjs")
    parser.add_argument("--max-bytes", type=int, default=DEFAULT_MAX_BYTES, help="Max output bytes (0 disables)")
    args = parser.parse_args(argv)
    if args.max_bytes < 0:
        parser.error("--max-bytes must be >= 0")
    out_resolved = args.output.resolve()
    scan_paths = [Path(__file__).resolve(), *args.scan]
    if any(p.resolve() == out_resolved for p in scan_paths):
        sys.stderr.write(f"error: output must differ from input: {args.output}\n")
        return 1
    try:
        theme_name, css, favicon = _compile_tailwind(scan_paths, args.theme, args.daisyui_dir)
        accent = args.accent or THEME_PRIMARY.get(args.theme, THEME_PRIMARY["neutral"])
        vega_js = _escape_inline(vlc.javascript_bundle("window.vegaEmbed = vegaEmbed;"), "script")
        app_js = build_app_js(build_chart_spec(accent=accent))
        lang_esc = html.escape(args.lang, quote=True)
        theme_esc = html.escape(theme_name, quote=True)
        title_esc = html.escape(args.title, quote=True)
        favicon_esc = html.escape(favicon, quote=True)
        safe_css = _escape_inline(css, "style")
        rendered = (
            f'<!doctype html><html lang="{lang_esc}" data-theme="{theme_esc}">'
            '<head><meta charset="utf-8">'
            '<meta name="viewport" content="width=device-width, initial-scale=1">'
            f"<title>{title_esc}</title>"
            f'<link rel="icon" href="{favicon_esc}">'
            f"<style>{safe_css}</style>"
            f"<script>{vega_js}</script></head>"
            f"<body>{build_body()}<script>{app_js}</script></body></html>\n"
        )
        size = len(rendered.encode("utf-8"))
        if args.max_bytes > 0 and size > args.max_bytes:
            sys.stderr.write(f"error: output is {size:,} bytes, exceeds --max-bytes {args.max_bytes:,}\n")
            return 1
        _write_atomic(args.output, rendered)
        sys.stdout.write(
            json.dumps({"ok": True, "output": str(args.output), "theme": theme_name, "bytes": size}) + "\n"
        )
    except (OSError, RuntimeError, ValueError, subprocess.TimeoutExpired) as exc:
        sys.stderr.write(f"error: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
