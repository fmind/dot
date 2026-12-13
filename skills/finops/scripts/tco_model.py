#!/usr/bin/env python3
"""Compute deterministic Decimal cloud + LLM monthly/annual TCO, compaction, P90 spikes, and cache breakeven."""

from __future__ import annotations

import argparse
import json
import sys
from decimal import ROUND_HALF_UP, Decimal, InvalidOperation
from pathlib import Path
from typing import Any

ONE_MILLION, ONE_THOUSAND = Decimal(1_000_000), Decimal(1_000)
CENT, FOUR_DP, ZERO, ONE = Decimal("0.01"), Decimal("0.0001"), Decimal(0), Decimal(1)

SCHEMA_HELP = """\
JSON scenario schema (requests_per_month = sessions/month for multi-turn workloads):
  {"p90_spike_mult"?: "1.50", "one_time_items"?: [{"name", "amount"}],
   "cloud_items"?: [{"name", "unit_price", "units", "monthly_growth"?: "0"}],
   "llm_workloads"?: [{"name", "turns"?: 1, "base_input_tokens", "turn_growth_tokens"?: 0,
     "output_tokens"?: 0, "compaction_cap_tokens"?, "cache_hit_ratio"?,
     "cache_write_mult"?: "1.25", "cache_read_mult"?: "0.10",
     "input_per_1m", "output_per_1m", "requests_per_month", "monthly_growth"?: "0"}]}
"""

_ROOT_KEYS = {"p90_spike_mult", "one_time_items", "cloud_items", "llm_workloads"}
_ONE_TIME_KEYS = {"name", "amount"}
_CLOUD_KEYS = {"name", "unit_price", "units", "monthly_growth"}
_LLM_KEYS = {
    "name",
    "turns",
    "base_input_tokens",
    "turn_growth_tokens",
    "output_tokens",
    "compaction_cap_tokens",
    "cache_hit_ratio",
    "cache_write_mult",
    "cache_read_mult",
    "input_per_1m",
    "output_per_1m",
    "requests_per_month",
    "monthly_growth",
}


def _check_keys(item: dict[str, Any], allowed: set[str], field: str) -> None:
    unknown = sorted(set(item) - allowed)
    if unknown:
        raise ValueError(f"{field} has unknown key(s): {', '.join(unknown)}")


def _dec(value: Any, field: str, *, allow_neg: bool = False) -> Decimal:
    if isinstance(value, bool) or value is None:
        raise ValueError(f"{field} must be a number")
    try:
        parsed = Decimal(str(value))
    except (InvalidOperation, ValueError) as error:
        raise ValueError(f"{field} is not a valid decimal: {value!r}") from error
    if not parsed.is_finite() or (not allow_neg and parsed < ZERO):
        raise ValueError(f"{field} must be finite and >= 0")
    return parsed


def _int(value: Any, field: str, *, minimum: int = 0) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < minimum:
        raise ValueError(f"{field} must be an integer >= {minimum}")
    return value


def _name(item: Any, field: str) -> str:
    if not isinstance(item, dict) or not isinstance(item.get("name"), str) or not item["name"].strip():
        raise ValueError(f"{field} must be a JSON object with non-empty string 'name'")
    return item["name"].strip()


def _money(amount: Decimal) -> str:
    return str(amount.quantize(CENT, rounding=ROUND_HALF_UP))


def _ratio(amount: Decimal) -> str:
    return str(amount.quantize(FOUR_DP, rounding=ROUND_HALF_UP))


def _growth_sum(growth: Decimal, months: int) -> Decimal:
    valid_months = _int(months, "months", minimum=1)
    if growth <= -ONE:
        raise ValueError("monthly_growth must be > -1")
    total, factor = ZERO, ONE
    for _ in range(valid_months):
        total += factor
        factor *= ONE + growth
    return total


def evaluate_llm_workload(item: dict[str, Any], months: int) -> tuple[dict[str, Any], dict[str, Decimal]]:
    name = _name(item, "llm_workloads[]")
    _check_keys(item, _LLM_KEYS, f"llm_workloads[{name}]")
    turns = _int(item.get("turns", 1), f"{name}.turns", minimum=1)
    base_in = _dec(item.get("base_input_tokens"), f"{name}.base_input_tokens")
    turn_growth = _dec(item.get("turn_growth_tokens", 0), f"{name}.turn_growth_tokens")
    out_per_turn = _dec(item.get("output_tokens", 0), f"{name}.output_tokens")
    raw_hit = item.get("cache_hit_ratio")
    hit = _dec(raw_hit, f"{name}.cache_hit_ratio") if raw_hit is not None else None
    if hit is not None and hit > ONE:
        raise ValueError(f"{name}.cache_hit_ratio must be <= 1")
    write_mult = _dec(item.get("cache_write_mult", "1.25"), f"{name}.cache_write_mult")
    read_mult = _dec(item.get("cache_read_mult", "0.10"), f"{name}.cache_read_mult")
    in_price = _dec(item.get("input_per_1m"), f"{name}.input_per_1m")
    out_price = _dec(item.get("output_per_1m"), f"{name}.output_per_1m")
    requests = _dec(item.get("requests_per_month"), f"{name}.requests_per_month")
    raw_cap = item.get("compaction_cap_tokens")
    cap = _dec(raw_cap, f"{name}.compaction_cap_tokens") if raw_cap is not None else None
    if cap is not None and cap <= ZERO:
        raise ValueError(f"{name}.compaction_cap_tokens must be > 0")
    growth = _dec(item.get("monthly_growth", 0), f"{name}.monthly_growth", allow_neg=True)

    turn_tokens = [base_in + Decimal(t) * turn_growth for t in range(turns)]
    uncomp_in = sum(turn_tokens, ZERO)
    comp_in = sum((min(tok, cap) if cap is not None else tok for tok in turn_tokens), ZERO)
    session_out = Decimal(turns) * out_per_turn
    eff_mult = ((ONE - hit) * write_mult + hit * read_mult) if hit is not None else ONE

    def _cost(in_toks: Decimal, mult: Decimal) -> Decimal:
        return (in_toks * mult * in_price + session_out * out_price) / ONE_MILLION

    m_uncomp, m_comp, m_uncached = (
        _cost(uncomp_in, eff_mult) * requests,
        _cost(comp_in, eff_mult) * requests,
        _cost(comp_in, ONE) * requests,
    )
    m_comp_save, m_cache_save = m_uncomp - m_comp, m_uncached - m_comp
    scale = _growth_sum(growth, months)
    be_reads = None if read_mult >= ONE else (ZERO if write_mult <= ONE else (write_mult - ONE) / (ONE - read_mult))
    be_ratio = (
        None if read_mult >= ONE else (ZERO if write_mult <= ONE else (write_mult - ONE) / (write_mult - read_mult))
    )
    summary = {
        "name": name,
        "turns": turns,
        "cache_enabled": hit is not None,
        "uncompacted_input_tokens_per_session": str(uncomp_in.quantize(ONE, rounding=ROUND_HALF_UP)),
        "compacted_input_tokens_per_session": str(comp_in.quantize(ONE, rounding=ROUND_HALF_UP)),
        "output_tokens_per_session": str(session_out.quantize(ONE, rounding=ROUND_HALF_UP)),
        "effective_input_multiplier": _ratio(eff_mult),
        "cache_breakeven_reads_per_write": _ratio(be_reads) if be_reads is not None else None,
        "cache_breakeven_hit_ratio": _ratio(be_ratio) if be_ratio is not None else None,
        "cost_per_1k_requests_usd": _money(_cost(comp_in, eff_mult) * ONE_THOUSAND),
        "monthly_uncompacted_usd": _money(m_uncomp),
        "monthly_compacted_usd": _money(m_comp),
        "monthly_compaction_savings_usd": _money(m_comp_save),
        "monthly_uncached_usd": _money(m_uncached),
        "monthly_cache_net_savings_usd": _money(m_cache_save),
        "horizon_usd": _money(m_comp * scale),
    }
    return summary, {
        "monthly": m_comp,
        "horizon": m_comp * scale,
        "comp_save": m_comp_save * scale,
        "cache_save": m_cache_save * scale,
    }


def evaluate_scenario(payload: dict[str, Any], months: int) -> dict[str, Any]:
    valid_months = _int(months, "months", minimum=1)
    if not isinstance(payload, dict):
        raise ValueError("Scenario root must be a JSON object")  # noqa: TRY004 - JSON schema validation error
    _check_keys(payload, _ROOT_KEYS, "scenario")
    one_time_raw, cloud_raw, llm_raw = (
        payload.get("one_time_items", []),
        payload.get("cloud_items", []),
        payload.get("llm_workloads", []),
    )
    if not all(isinstance(x, list) for x in (one_time_raw, cloud_raw, llm_raw)):
        raise ValueError("one_time_items, cloud_items, and llm_workloads must be JSON arrays")
    raw_spike = payload.get("p90_spike_mult")
    p90 = _dec(raw_spike, "p90_spike_mult") if raw_spike is not None else None
    if p90 is not None and p90 < ONE:
        raise ValueError("p90_spike_mult must be >= 1")

    one_time_res, one_time_total = [], ZERO
    for raw in one_time_raw:
        n = _name(raw, "one_time_items[]")
        _check_keys(raw, _ONE_TIME_KEYS, f"one_time_items[{n}]")
        amt = _dec(raw.get("amount"), f"{n}.amount")
        one_time_res.append({"name": n, "amount_usd": _money(amt)})
        one_time_total += amt

    cl_res, cl_m, cl_h = [], ZERO, ZERO
    for raw in cloud_raw:
        n = _name(raw, "cloud_items[]")
        _check_keys(raw, _CLOUD_KEYS, f"cloud_items[{n}]")
        m = _dec(raw.get("unit_price"), f"{n}.unit_price") * _dec(raw.get("units"), f"{n}.units")
        g = _dec(raw.get("monthly_growth", 0), f"{n}.monthly_growth", allow_neg=True)
        h = m * _growth_sum(g, valid_months)
        cl_res.append({"name": n, "monthly_usd": _money(m), "horizon_usd": _money(h), "monthly_growth": _ratio(g)})
        cl_m, cl_h = cl_m + m, cl_h + h

    llm_res, llm_m, llm_h, comp_save, cache_save = [], ZERO, ZERO, ZERO, ZERO
    for raw in llm_raw:
        s, t = evaluate_llm_workload(raw, valid_months)
        llm_res.append(s)
        llm_m, llm_h, comp_save, cache_save = (
            llm_m + t["monthly"],
            llm_h + t["horizon"],
            comp_save + t["comp_save"],
            cache_save + t["cache_save"],
        )

    m_run, h_run = cl_m + llm_m, cl_h + llm_h
    totals: dict[str, Any] = {
        "one_time_total_usd": _money(one_time_total),
        "cloud_monthly_usd": _money(cl_m),
        "cloud_horizon_usd": _money(cl_h),
        "llm_monthly_usd": _money(llm_m),
        "llm_horizon_usd": _money(llm_h),
        "monthly_total_usd": _money(m_run),
        "horizon_run_rate_usd": _money(h_run),
        "horizon_total_usd": _money(h_run + one_time_total),
        "compaction_horizon_savings_usd": _money(comp_save),
        "cache_horizon_net_savings_usd": _money(cache_save),
    }
    if p90 is not None:
        totals |= {
            "p90_spike_mult": _ratio(p90),
            "p90_monthly_total_usd": _money(m_run * p90),
            "p90_horizon_run_rate_usd": _money(h_run * p90),
            "p90_horizon_total_usd": _money(h_run * p90 + one_time_total),
        }
    return {
        "months": valid_months,
        "one_time_items": one_time_res,
        "cloud_items": cl_res,
        "llm_workloads": llm_res,
        "totals": totals,
    }


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(
        description=__doc__,
        epilog=SCHEMA_HELP,
        formatter_class=argparse.RawDescriptionHelpFormatter,
        allow_abbrev=False,
    )
    if sys.version_info >= (3, 14):
        parser.suggest_on_error = True
    parser.add_argument("scenario", help="Path to scenario JSON file, or '-' for stdin")
    parser.add_argument("--months", type=int, default=12, help="Horizon length in months (default: 12)")
    parser.add_argument("--json", action="store_true", dest="as_json", help="Emit structured JSON output")
    args = parser.parse_args(argv)
    if args.months < 1:
        parser.error("--months must be >= 1")
    try:
        raw = sys.stdin.read() if args.scenario == "-" else Path(args.scenario).read_text(encoding="utf-8")
        report = evaluate_scenario(json.loads(raw), args.months)
    except (ArithmeticError, OSError, ValueError, json.JSONDecodeError) as error:
        sys.stderr.write((json.dumps({"ok": False, "error": str(error)}) if args.as_json else f"Error: {error}") + "\n")
        return 1
    if args.as_json:
        sys.stdout.write(json.dumps(report, indent=2) + "\n")
    else:
        t = report["totals"]
        p90_note = f" | P90 total ${t['p90_horizon_total_usd']}" if "p90_horizon_total_usd" in t else ""
        sys.stdout.write(
            f"FinOps TCO ({report['months']}mo): ${t['monthly_total_usd']}/mo | run-rate ${t['horizon_run_rate_usd']} "
            f"| one-time ${t['one_time_total_usd']} | total ${t['horizon_total_usd']}{p90_note}\n"
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
