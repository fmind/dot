#!/usr/bin/env -S python3 -I
"""Validate WBS P10/P50/P90 effort estimates with exact Decimal totals."""

import argparse
import contextlib
import json
import os
import stat
import sys
from collections.abc import Sequence
from dataclasses import dataclass
from decimal import ROUND_HALF_UP, Decimal, InvalidOperation, localcontext
from pathlib import Path
from typing import Any

MAX_INPUT_BYTES = 2 * 1024 * 1024
MAX_ABS = Decimal("1e20")
MAX_RESULT = Decimal("1e30")
ZERO = Decimal(0)
ONE = Decimal(1)
HUNDRED = Decimal(100)
MAX_LEAF_P50 = Decimal(10)
MIN_OVERHEAD_SHARE = Decimal("0.20")
MAX_UTILIZATION = Decimal("0.80")
DEFAULT_WORK_DAYS = Decimal(220)
SYSTEM_SYMLINKS = frozenset({"/var", "/etc"})

ROOT_KEYS = frozenset({"tasks", "pricing"})
PRICING_KEYS = frozenset(
    {"rate", "currency", "tax_rate", "discount_pct", "contingency_pct", "utilization", "working_days_per_year"}
)
TASK_KEYS = frozenset({"id", "phase", "p10", "p50", "p90", "category"})


class EstimateError(ValueError):
    """Raised when an estimate spec cannot be parsed or validated."""


@dataclass(slots=True, frozen=True)
class Pricing:
    """Parsed commercial pricing inputs."""

    rate: Decimal
    currency: str
    tax: Decimal
    cont: Decimal
    disc: Decimal
    util: Decimal
    wdays: Decimal


@dataclass(slots=True, frozen=True)
class Task:
    """Parsed WBS leaf task."""

    tid: str
    phase: str
    cat: str
    p10: Decimal
    p50: Decimal
    p90: Decimal


def _reject_constant(token: str) -> Any:
    raise EstimateError(f"Non-finite JSON constant rejected: {token}")


def _check_keys(obj: dict[str, Any], allowed: frozenset[str], field: str) -> None:
    unknown = sorted(k for k in obj if k not in allowed)
    if unknown:
        raise EstimateError(f"{field} has unknown key(s): {', '.join(unknown)}")


def _parse_dec(raw: Any, field: str, *, allow_neg: bool = False) -> Decimal:
    if raw is None or isinstance(raw, bool) or not isinstance(raw, (str, int, float)):
        raise EstimateError(f"{field} must be a finite decimal number")
    text = raw.strip() if isinstance(raw, str) else str(raw)
    if not text:
        raise EstimateError(f"{field} must be a finite decimal number")
    try:
        val = Decimal(text)
    except InvalidOperation as exc:
        raise EstimateError(f"{field} must be a finite decimal number") from exc
    if not val.is_finite():
        raise EstimateError(f"{field} must be a finite decimal number")
    if abs(val) > MAX_ABS:
        raise EstimateError(f"{field} overflow: exceeds safe magnitude")
    if not allow_neg and val < ZERO:
        raise EstimateError(f"{field} must be >= 0")
    return val


def _fmt(val: Decimal, places: int) -> str:
    if abs(val) > MAX_RESULT:
        raise EstimateError("numeric overflow during calculation")
    quant = Decimal(10) ** -places
    rounded = val.quantize(quant, rounding=ROUND_HALF_UP)
    if rounded == ZERO:
        rounded = ZERO.quantize(quant)
    return f"{rounded:.{places}f}"


def _fmt_exact(val: Decimal) -> str:
    normalized = val.normalize()
    if normalized == ZERO:
        return "0"
    return format(normalized, "f")


def _q2(val: Decimal) -> Decimal:
    if abs(val) > MAX_RESULT:
        raise EstimateError("numeric overflow during calculation")
    return val.quantize(Decimal("0.01"), rounding=ROUND_HALF_UP)


def _check_regular_no_symlink(path: Path, label: str) -> None:
    try:
        st = path.lstat()
    except OSError as exc:
        raise EstimateError(f"cannot read {label}: {path}") from exc
    if stat.S_ISLNK(st.st_mode):
        raise EstimateError(f"refusing symlinked {label}: {path}")
    for parent in path.parents:
        if str(parent) in SYSTEM_SYMLINKS or (
            sys.platform == "darwin" and parent.parent == Path("/") and parent.name == "tmp"
        ):
            break
        if parent.is_symlink():
            raise EstimateError(f"refusing symlinked ancestor for {label}: {parent}")
    if not stat.S_ISREG(st.st_mode):
        raise EstimateError(f"{label} must be a regular file: {path}")


def _read_input(source: str) -> bytes:
    if source == "-":
        data = sys.stdin.buffer.read(MAX_INPUT_BYTES + 1)
    else:
        path = Path(source)
        _check_regular_no_symlink(path, "spec file")
        try:
            with path.open("rb") as fh:
                data = fh.read(MAX_INPUT_BYTES + 1)
        except OSError as exc:
            raise EstimateError(f"cannot read spec file: {path}") from exc
    if len(data) > MAX_INPUT_BYTES:
        raise EstimateError(f"spec input exceeds {MAX_INPUT_BYTES} bytes limit")
    return bytes(data)


def _parse_pricing(raw: Any) -> tuple[Pricing, list[str]]:
    if not isinstance(raw, dict):
        raise EstimateError("estimate spec requires non-empty 'tasks' list and 'pricing' object")
    _check_keys(raw, PRICING_KEYS, "pricing")
    rate = _parse_dec(raw.get("rate"), "pricing.rate")
    currency = raw.get("currency")
    if not isinstance(currency, str) or not currency.strip() or rate <= ZERO:
        raise EstimateError("pricing requires rate > 0 and non-empty string 'currency'")
    tax = _parse_dec(raw["tax_rate"], "pricing.tax_rate") if "tax_rate" in raw else ZERO
    cont = _parse_dec(raw["contingency_pct"], "pricing.contingency_pct") if "contingency_pct" in raw else ZERO
    disc = _parse_dec(raw["discount_pct"], "pricing.discount_pct") if "discount_pct" in raw else ZERO
    util = _parse_dec(raw["utilization"], "pricing.utilization") if "utilization" in raw else MAX_UTILIZATION
    wdays = (
        _parse_dec(raw["working_days_per_year"], "pricing.working_days_per_year")
        if "working_days_per_year" in raw
        else DEFAULT_WORK_DAYS
    )
    if not (
        ZERO <= tax <= ONE
        and ZERO <= cont <= HUNDRED
        and ZERO <= disc <= HUNDRED
        and ZERO < util <= ONE
        and wdays > ZERO
    ):
        raise EstimateError("pricing percentages/utilization/working_days_per_year out of bounds")
    violations: list[str] = []
    if util > MAX_UTILIZATION:
        violations.append(f"pricing.utilization ({_fmt_exact(util)}) exceeds maximum allowed 0.80 (80%).")
    return Pricing(rate, currency.strip(), tax, cont, disc, util, wdays), violations


def _parse_task(idx: int, raw: Any) -> Task:
    if not isinstance(raw, dict):
        raise EstimateError(f"tasks[{idx}] must be a JSON object")
    _check_keys(raw, TASK_KEYS, f"tasks[{idx}]")
    tid = raw.get("id")
    phase = raw.get("phase")
    raw_cat = raw.get("category")
    cat = "delivery" if raw_cat is None else (raw_cat.strip().lower() if isinstance(raw_cat, str) else "")
    if not isinstance(tid, str) or not tid.strip() or not isinstance(phase, str) or not phase.strip():
        raise EstimateError(f"tasks[{idx}] requires non-empty id, phase, and category in {{delivery, overhead}}")
    if cat not in {"delivery", "overhead"}:
        raise EstimateError(f"tasks[{idx}] requires non-empty id, phase, and category in {{delivery, overhead}}")
    clean_id = tid.strip()
    return Task(
        tid=clean_id,
        phase=phase.strip(),
        cat=cat,
        p10=_parse_dec(raw.get("p10"), f"{clean_id}.p10"),
        p50=_parse_dec(raw.get("p50"), f"{clean_id}.p50"),
        p90=_parse_dec(raw.get("p90"), f"{clean_id}.p90"),
    )


def _net_excl_tax(days: Decimal, pricing: Pricing) -> Decimal:
    sub = _q2(days * pricing.rate)
    disc = _q2(sub * pricing.disc / HUNDRED)
    cont = _q2((sub - disc) * pricing.cont / HUNDRED)
    return sub - disc + cont


def _aggregate(tasks: list[Task], violations: list[str]) -> dict[str, Any]:
    seen: set[str] = set()
    phases: dict[str, dict[str, Any]] = {}
    s10 = s50 = s90 = del_p50 = ovh_p50 = rss_lo = rss_hi = ZERO
    for task in tasks:
        if task.tid in seen:
            violations.append(f"Duplicate task id '{task.tid}'.")
        seen.add(task.tid)
        if not (ZERO < task.p10 < task.p50 < task.p90):
            violations.append(f"Task '{task.tid}' must satisfy 0 < p10 < p50 < p90.")
        elif (task.p90 - task.p50) < (task.p50 - task.p10):
            violations.append(f"Task '{task.tid}' is not right-skewed: (p90 - p50) < (p50 - p10).")
        if task.p50 > MAX_LEAF_P50:
            violations.append(f"Task '{task.tid}' leaf p50 ({_fmt_exact(task.p50)} days) exceeds the 10-day cap.")
        s10 += task.p10
        s50 += task.p50
        s90 += task.p90
        if task.cat == "overhead":
            ovh_p50 += task.p50
        else:
            del_p50 += task.p50
        d_lo = task.p50 - task.p10
        d_hi = task.p90 - task.p50
        rss_lo += d_lo * d_lo
        rss_hi += d_hi * d_hi
        bucket = phases.setdefault(
            task.phase, {"phase": task.phase, "task_count": 0, "p10": ZERO, "p50": ZERO, "p90": ZERO}
        )
        bucket["task_count"] += 1
        bucket["p10"] += task.p10
        bucket["p50"] += task.p50
        bucket["p90"] += task.p90
    return {
        "s10": s10,
        "s50": s50,
        "s90": s90,
        "del_p50": del_p50,
        "ovh_p50": ovh_p50,
        "rss_lo": rss_lo,
        "rss_hi": rss_hi,
        "phases": list(phases.values()),
    }


def evaluate_spec(raw: bytes) -> dict[str, Any]:
    """Validate a WBS estimate spec JSON document and compute exact Decimal totals."""
    try:
        doc = json.loads(raw.decode("utf-8"), parse_constant=_reject_constant)
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise EstimateError(f"invalid JSON spec: {exc}") from exc
    if not isinstance(doc, dict) or not isinstance(doc.get("tasks"), list) or not doc["tasks"] or "pricing" not in doc:
        raise EstimateError("estimate spec requires non-empty 'tasks' list and 'pricing' object")
    _check_keys(doc, ROOT_KEYS, "spec")
    with localcontext() as ctx:
        ctx.prec = 50
        ctx.rounding = ROUND_HALF_UP
        try:
            pricing, violations = _parse_pricing(doc["pricing"])
            tasks = [_parse_task(i + 1, item) for i, item in enumerate(doc["tasks"])]
            agg = _aggregate(tasks, violations)
            ovh_share = agg["ovh_p50"] / agg["s50"] if agg["s50"] > ZERO else ZERO
            if ovh_share < MIN_OVERHEAD_SHARE:
                violations.append(f"Overhead share is {_fmt(ovh_share * HUNDRED, 2)}%; must be >= 20.00%.")
            rss_p10 = agg["s50"] - agg["rss_lo"].sqrt()
            rss_p90 = agg["s50"] + agg["rss_hi"].sqrt()
            sub = _q2(agg["s50"] * pricing.rate)
            disc = _q2(sub * pricing.disc / HUNDRED)
            cont = _q2((sub - disc) * pricing.cont / HUNDRED)
            excl = sub - disc + cont
            tax = _q2(excl * pricing.tax)
            eff_days = _q2(agg["s50"] / pricing.util)
            util_str = _fmt(pricing.util, 2) if pricing.util == _q2(pricing.util) else _fmt_exact(pricing.util)
            phases = [
                {
                    "phase": ph["phase"],
                    "task_count": ph["task_count"],
                    "p10_days": _fmt(ph["p10"], 2),
                    "p50_days": _fmt(ph["p50"], 2),
                    "p90_days": _fmt(ph["p90"], 2),
                    "p50_subtotal_excl_tax": _fmt(ph["p50"] * pricing.rate, 2),
                }
                for ph in agg["phases"]
            ]
            return {
                "ok": not violations,
                "task_count": len(tasks),
                "currency": pricing.currency,
                "effort_days": {
                    "linear": {"p10": _fmt(agg["s10"], 2), "p50": _fmt(agg["s50"], 2), "p90": _fmt(agg["s90"], 2)},
                    "rss_combined": {"p10": _fmt(rss_p10, 2), "p50": _fmt(agg["s50"], 2), "p90": _fmt(rss_p90, 2)},
                    "delivery_p50": _fmt(agg["del_p50"], 2),
                    "overhead_p50": _fmt(agg["ovh_p50"], 2),
                    "overhead_share_pct": _fmt(ovh_share * HUNDRED, 2),
                    "utilization": util_str,
                    "effective_days_p50": _fmt(eff_days, 2),
                    "working_days_per_year": _fmt_exact(pricing.wdays),
                    "fte_years_p50": _fmt(eff_days / pricing.wdays, 3),
                },
                "phases": phases,
                "pricing": {
                    "rate": _fmt(pricing.rate, 2),
                    "currency": pricing.currency,
                    "tax_rate": _fmt_exact(pricing.tax),
                    "discount_pct": _fmt(pricing.disc, 2),
                    "contingency_pct": _fmt(pricing.cont, 2),
                    "subtotal_excl_tax": _fmt(sub, 2),
                    "discount": _fmt(disc, 2),
                    "contingency": _fmt(cont, 2),
                    "total_excl_tax": _fmt(excl, 2),
                    "tax": _fmt(tax, 2),
                    "total_incl_tax": _fmt(excl + tax, 2),
                    "rss_p10_excl_tax": _fmt(_net_excl_tax(rss_p10, pricing), 2),
                    "rss_p90_excl_tax": _fmt(_net_excl_tax(rss_p90, pricing), 2),
                    "linear_p90_excl_tax": _fmt(_net_excl_tax(agg["s90"], pricing), 2),
                },
                "violations": violations,
            }
        except InvalidOperation as exc:
            raise EstimateError("numeric overflow during calculation") from exc


def _write_text(rep: dict[str, Any]) -> None:
    status = "OK" if rep["ok"] else "FAILED"
    eff = rep["effort_days"]
    pr = rep["pricing"]
    sys.stdout.write(
        f"Status: {status} ({rep['task_count']} tasks) | P50={eff['linear']['p50']}d "
        f"(RSS P90={eff['rss_combined']['p90']}d) | {pr['total_excl_tax']} excl. tax -> "
        f"{pr['total_incl_tax']} {rep['currency']} incl. tax\n"
    )
    for msg in rep["violations"]:
        sys.stdout.write(f"  - {msg}\n")


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI flags, evaluate the WBS estimate, and emit text or JSON."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("spec", help="JSON WBS spec path or '-' for stdin")
    parser.add_argument("--json", action="store_true", help="Emit structured JSON")
    try:
        args = parser.parse_args(argv)
        rep = evaluate_spec(_read_input(args.spec))
        if args.json:
            sys.stdout.write(json.dumps(rep) + "\n")
        else:
            _write_text(rep)
        sys.stdout.flush()
        return 0 if rep["ok"] else 1
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except EstimateError as exc:
        sys.stderr.write(f"error: {exc}\n")
        return 1


if __name__ == "__main__":
    raise SystemExit(main())
