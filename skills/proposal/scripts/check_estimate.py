#!/usr/bin/env python3
"""Validate WBS P10/P50/P90 effort estimates and compute exact Decimal commercial totals."""

from __future__ import annotations

import argparse
import json
import sys
from decimal import ROUND_HALF_UP, Decimal, InvalidOperation
from pathlib import Path
from typing import Any

CENT, ZERO, ONE = Decimal("0.01"), Decimal(0), Decimal(1)
MAX_LEAF_P50, MIN_OVERHEAD_SHARE, MAX_UTILIZATION = Decimal(10), Decimal("0.20"), Decimal("0.80")
MAX_INPUT_BYTES = 2 * 1024 * 1024

SCHEMA_HELP = """\
JSON WBS estimate schema:
  {"tasks": [{"id", "phase", "p10", "p50", "p90", "category"?: "delivery"|"overhead"}],
   "pricing": {"rate", "currency", "tax_rate"?: 0..1, "discount_pct"?: 0..100,
               "contingency_pct"?: 0..100, "utilization"?: 0..1 (default 0.80),
               "working_days_per_year"?: 220}}
Note: tax_rate and utilization are 0..1 decimals; discount_pct and contingency_pct are 0..100 percentages.
"""

_ROOT_KEYS = {"tasks", "pricing"}
_PRICING_KEYS = {
    "rate",
    "currency",
    "tax_rate",
    "discount_pct",
    "contingency_pct",
    "utilization",
    "working_days_per_year",
}
_TASK_KEYS = {"id", "phase", "p10", "p50", "p90", "category"}


def _check_keys(item: dict[str, Any], allowed: set[str], field: str) -> None:
    unknown = sorted(set(item) - allowed)
    if unknown:
        raise ValueError(f"{field} has unknown key(s): {', '.join(unknown)}.")


def _net_excl_tax(days: Decimal, rate: Decimal, disc_pct: Decimal, cont_pct: Decimal) -> Decimal:
    sub = _q2(days * rate)
    disc = _q2(sub * disc_pct / Decimal(100))
    cont = _q2((sub - disc) * cont_pct / Decimal(100))
    return sub - disc + cont


def _q2(value: Decimal) -> Decimal:
    return value.quantize(CENT, rounding=ROUND_HALF_UP)


def _s2(value: Decimal) -> str:
    return f"{_q2(value):.2f}"


def _format_decimal_exact(value: Decimal) -> str:
    normalized = value.normalize()
    return "0" if normalized == 0 else format(normalized, "f")


def _dec(raw: Any, field: str) -> Decimal:
    if isinstance(raw, bool) or not isinstance(raw, (int, float, str)):
        raise ValueError(f"{field} must be a number.")  # noqa: TRY004 - JSON schema validation error
    try:
        val = Decimal(str(raw).strip())
    except InvalidOperation as exc:
        raise ValueError(f"{field} is not a valid decimal: {raw!r}") from exc
    if not val.is_finite():
        raise ValueError(f"{field} must be finite.")
    return val


def _parse_pricing(raw: dict[str, Any]) -> tuple[dict[str, Any], list[str]]:
    _check_keys(raw, _PRICING_KEYS, "pricing")
    rate = _dec(raw.get("rate"), "pricing.rate")
    currency = raw.get("currency", "").strip() if isinstance(raw.get("currency"), str) else ""
    if rate <= 0 or not currency:
        raise ValueError("pricing requires rate > 0 and non-empty string 'currency'.")
    tax = _dec(raw.get("tax_rate", 0), "pricing.tax_rate")
    cont = _dec(raw.get("contingency_pct", 0), "pricing.contingency_pct")
    disc = _dec(raw.get("discount_pct", 0), "pricing.discount_pct")
    util = _dec(raw.get("utilization", "0.80"), "pricing.utilization")
    wdays = _dec(raw.get("working_days_per_year", 220), "pricing.working_days_per_year")
    if not (ZERO <= tax <= ONE and ZERO <= cont <= 100 and ZERO <= disc <= 100 and ZERO < util <= ONE and wdays > 0):
        raise ValueError("pricing percentages/utilization/working_days_per_year out of bounds.")
    violations = (
        [f"pricing.utilization ({util}) exceeds maximum allowed {MAX_UTILIZATION} (80%)."]
        if util > MAX_UTILIZATION
        else []
    )
    return {
        "rate": rate,
        "currency": currency,
        "tax": tax,
        "cont": cont,
        "disc": disc,
        "util": util,
        "wdays": wdays,
    }, violations


def _aggregate_tasks(raw_tasks: list[Any], violations: list[str]) -> dict[str, Any]:
    seen: set[str] = set()
    phases: dict[str, dict[str, Decimal]] = {}
    s10 = s50 = s90 = del_p50 = ovh_p50 = rss_lo = rss_hi = ZERO
    for idx, entry in enumerate(raw_tasks, start=1):
        if not isinstance(entry, dict):
            raise ValueError(f"tasks[{idx}] must be a JSON object.")  # noqa: TRY004 - JSON schema validation error
        _check_keys(entry, _TASK_KEYS, f"tasks[{idx}]")
        tid = entry["id"].strip() if isinstance(entry.get("id"), str) else ""
        phase = entry["phase"].strip() if isinstance(entry.get("phase"), str) else ""
        cat = "delivery" if entry.get("category") is None else str(entry.get("category")).strip().lower()
        if not tid or not phase or cat not in {"delivery", "overhead"}:
            raise ValueError(f"tasks[{idx}] requires non-empty id, phase, and category in {{delivery, overhead}}.")
        if tid in seen:
            violations.append(f"Duplicate task id {tid!r}.")
        seen.add(tid)
        p10, p50, p90 = (
            _dec(entry.get("p10"), f"{tid}.p10"),
            _dec(entry.get("p50"), f"{tid}.p50"),
            _dec(entry.get("p90"), f"{tid}.p90"),
        )
        if not (ZERO < p10 < p50 < p90):
            violations.append(f"Task {tid!r} must satisfy 0 < p10 < p50 < p90.")
        elif (p90 - p50) < (p50 - p10):
            violations.append(f"Task {tid!r} is not right-skewed: (p90 - p50) < (p50 - p10).")
        if p50 > MAX_LEAF_P50:
            violations.append(f"Task {tid!r} leaf p50 ({p50} days) exceeds the {MAX_LEAF_P50}-day cap.")
        s10, s50, s90 = s10 + p10, s50 + p50, s90 + p90
        if cat == "overhead":
            ovh_p50 += p50
        else:
            del_p50 += p50
        rss_lo, rss_hi = rss_lo + (p50 - p10) ** 2, rss_hi + (p90 - p50) ** 2
        b = phases.setdefault(phase, {"p10": ZERO, "p50": ZERO, "p90": ZERO, "tasks": ZERO})
        b["p10"], b["p50"], b["p90"], b["tasks"] = b["p10"] + p10, b["p50"] + p50, b["p90"] + p90, b["tasks"] + 1
    return {
        "s10": s10,
        "s50": s50,
        "s90": s90,
        "del_p50": del_p50,
        "ovh_p50": ovh_p50,
        "rss_lo": rss_lo,
        "rss_hi": rss_hi,
        "phases": phases,
    }


def evaluate_spec(spec: dict[str, Any]) -> dict[str, Any]:
    """Validate a WBS estimate spec and compute exact Decimal effort and pricing totals."""
    if (
        not isinstance(spec, dict)
        or not isinstance(spec.get("tasks"), list)
        or not spec["tasks"]
        or not isinstance(spec.get("pricing"), dict)
    ):
        raise ValueError("Estimate spec requires non-empty 'tasks' list and 'pricing' object.")
    _check_keys(spec, _ROOT_KEYS, "spec")
    p, violations = _parse_pricing(spec["pricing"])
    agg = _aggregate_tasks(spec["tasks"], violations)
    s10, s50, s90, ovh = agg["s10"], agg["s50"], agg["s90"], agg["ovh_p50"]
    ovh_share = (ovh / s50) if s50 > 0 else ZERO
    if ovh_share < MIN_OVERHEAD_SHARE:
        violations.append(f"Overhead share is {_s2(ovh_share * 100)}%; must be >= 20.00%.")
    rss_p10, rss_p90 = s50 - agg["rss_lo"].sqrt(), s50 + agg["rss_hi"].sqrt()
    rate = p["rate"]
    sub = _q2(s50 * rate)
    disc = _q2(sub * p["disc"] / Decimal(100))
    cont = _q2((sub - disc) * p["cont"] / Decimal(100))
    excl = sub - disc + cont
    tax_amt = _q2(excl * p["tax"])
    eff_days = _q2(s50 / p["util"])
    fte_yr = (eff_days / p["wdays"]).quantize(Decimal("0.001"), rounding=ROUND_HALF_UP)
    return {
        "ok": not violations,
        "task_count": len(spec["tasks"]),
        "currency": p["currency"],
        "effort_days": {
            "linear": {"p10": _s2(s10), "p50": _s2(s50), "p90": _s2(s90)},
            "rss_combined": {"p10": _s2(rss_p10), "p50": _s2(s50), "p90": _s2(rss_p90)},
            "delivery_p50": _s2(agg["del_p50"]),
            "overhead_p50": _s2(ovh),
            "overhead_share_pct": _s2(ovh_share * 100),
            "utilization": _format_decimal_exact(p["util"]) if p["util"] != _q2(p["util"]) else f"{p['util']:.2f}",
            "effective_days_p50": _s2(eff_days),
            "working_days_per_year": _format_decimal_exact(p["wdays"]),
            "fte_years_p50": f"{fte_yr:.3f}",
        },
        "phases": [
            {
                "phase": name,
                "task_count": int(v["tasks"]),
                "p10_days": _s2(v["p10"]),
                "p50_days": _s2(v["p50"]),
                "p90_days": _s2(v["p90"]),
                "p50_subtotal_excl_tax": _s2(v["p50"] * rate),
            }
            for name, v in agg["phases"].items()
        ],
        "pricing": {
            "rate": _s2(rate),
            "currency": p["currency"],
            "tax_rate": _format_decimal_exact(p["tax"]),
            "discount_pct": _s2(p["disc"]),
            "contingency_pct": _s2(p["cont"]),
            "subtotal_excl_tax": _s2(sub),
            "discount": _s2(disc),
            "contingency": _s2(cont),
            "total_excl_tax": _s2(excl),
            "tax": _s2(tax_amt),
            "total_incl_tax": _s2(excl + tax_amt),
            "rss_p10_excl_tax": _s2(_net_excl_tax(rss_p10, rate, p["disc"], p["cont"])),
            "rss_p90_excl_tax": _s2(_net_excl_tax(rss_p90, rate, p["disc"], p["cont"])),
            "linear_p90_excl_tax": _s2(_net_excl_tax(s90, rate, p["disc"], p["cont"])),
        },
        "violations": violations,
    }


def _read_bounded_spec(source: str) -> str:
    limit = MAX_INPUT_BYTES + 1
    if source == "-":
        raw = bytes(sys.stdin.buffer.read(limit))
    else:
        path = Path(source)
        if path.is_symlink():
            raise ValueError(f"Refusing symlinked spec file: {source}")
        with path.open("rb") as handle:
            raw = handle.read(limit)
    if len(raw) > MAX_INPUT_BYTES:
        raise ValueError(f"Spec input exceeds {MAX_INPUT_BYTES} bytes limit.")
    return raw.decode("utf-8")


def main(argv: list[str] | None = None) -> int:
    """Parse CLI arguments, validate a WBS estimate spec, and print totals."""
    parser = argparse.ArgumentParser(
        description=__doc__,
        epilog=SCHEMA_HELP,
        formatter_class=argparse.RawDescriptionHelpFormatter,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("spec", help="Path to JSON WBS estimate file, or '-' for stdin.")
    parser.add_argument("--json", dest="json_output", action="store_true", help="Emit structured JSON on stdout.")
    args = parser.parse_args(argv)
    try:
        raw = _read_bounded_spec(args.spec)
        result = evaluate_spec(json.loads(raw, parse_float=Decimal))
    except (OSError, ValueError, ArithmeticError, json.JSONDecodeError) as exc:
        sys.stderr.write((json.dumps({"ok": False, "error": str(exc)}) if args.json_output else f"Error: {exc}") + "\n")
        return 1
    if args.json_output:
        sys.stdout.write(json.dumps(result, indent=2) + "\n")
    else:
        e, pr = result["effort_days"], result["pricing"]
        sys.stdout.write(
            f"Status: {'OK' if result['ok'] else 'FAILED'} ({result['task_count']} tasks) | "
            f"P50={e['linear']['p50']}d (RSS P90={e['rss_combined']['p90']}d) | "
            f"{pr['total_excl_tax']} excl. tax -> {pr['total_incl_tax']} {result['currency']} incl. tax\n"
        )
        for v in result["violations"]:
            sys.stdout.write(f"  - {v}\n")
    return 0 if result["ok"] else 1


if __name__ == "__main__":
    raise SystemExit(main())
