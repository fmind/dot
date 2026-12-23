#!/usr/bin/env python3
"""Compute deterministic Decimal cloud + LLM monthly/annual TCO, compaction, P90 spikes, and cache breakeven."""

from __future__ import annotations

import argparse
import json
import sys
from collections.abc import Mapping, Sequence
from dataclasses import dataclass
from decimal import ROUND_FLOOR, ROUND_HALF_UP, Decimal, InvalidOperation
from pathlib import Path
from typing import Any

ONE_MILLION, ONE_THOUSAND = Decimal(1_000_000), Decimal(1_000)
CENT, FOUR_DP, ZERO, ONE = Decimal("0.01"), Decimal("0.0001"), Decimal(0), Decimal(1)
MAX_MONTHS = 1_200
MAX_TURNS = 1_000_000
MAX_INPUT_BYTES = 2 * 1024 * 1024

SCHEMA_HELP = """\
JSON scenario schema (requests_per_month = sessions/month for multi-turn workloads):
  {"p90_spike_mult"?: "1.50", "one_time_items"?: [{"name", "amount"}],
   "cloud_items"?: [{"name", "unit_price", "units", "monthly_growth"?: "0"}],
   "llm_workloads"?: [{"name", "turns"?: 1, "base_input_tokens", "turn_growth_tokens"?: 0,
     "output_tokens"?: 0, "compaction_cap_tokens"?, "cache_hit_ratio"?,
     "cache_write_mult"?: "1.25", "cache_read_mult"?: "0.10",
     "input_per_1m", "output_per_1m", "requests_per_month", "monthly_growth"?: "0"}]}
"""

_ROOT_KEYS = frozenset({"p90_spike_mult", "one_time_items", "cloud_items", "llm_workloads"})
_ONE_TIME_KEYS = frozenset({"name", "amount"})
_CLOUD_KEYS = frozenset({"name", "unit_price", "units", "monthly_growth"})
_LLM_KEYS = frozenset(
    {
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
)


@dataclass(frozen=True, slots=True)
class CloudTotals:
    """Evaluated summary and raw horizon totals for one cloud item."""

    summary: dict[str, Any]
    monthly: Decimal
    horizon: Decimal


def _check_keys(item: Mapping[str, Any], allowed: frozenset[str], field: str) -> None:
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
    if not parsed.is_finite():
        raise ValueError(f"{field} must be finite")
    if not allow_neg and parsed < ZERO:
        raise ValueError(f"{field} must be >= 0")
    return parsed


def _int(value: Any, field: str, *, minimum: int = 0, maximum: int | None = None) -> int:
    if isinstance(value, bool) or not isinstance(value, int) or value < minimum:
        raise ValueError(f"{field} must be an integer >= {minimum}")
    if maximum is not None and value > maximum:
        raise ValueError(f"{field} must be an integer <= {maximum}")
    return value


def _name(item: Any, field: str) -> str:
    if not isinstance(item, dict):
        raise TypeError(f"{field} must be a JSON object with non-empty string 'name'")
    raw_name = item.get("name")
    if not isinstance(raw_name, str) or not raw_name.strip():
        raise ValueError(f"{field} must be a JSON object with non-empty string 'name'")
    return str(raw_name).strip()


def _money(amount: Decimal) -> str:
    return str(amount.quantize(CENT, rounding=ROUND_HALF_UP))


def _ratio(amount: Decimal) -> str:
    return str(amount.quantize(FOUR_DP, rounding=ROUND_HALF_UP))


def _growth_sum(growth: Decimal, months: int, field: str = "monthly_growth") -> Decimal:
    valid_months = _int(months, "months", minimum=1, maximum=MAX_MONTHS)
    if growth <= -ONE:
        raise ValueError(f"{field} must be > -1")
    if growth == ZERO:
        return Decimal(valid_months)
    total, factor = ZERO, ONE
    for _ in range(valid_months):
        total += factor
        factor *= ONE + growth
    return total


def _session_input_tokens(
    turns: int, base_in: Decimal, turn_growth: Decimal, cap: Decimal | None
) -> tuple[Decimal, Decimal]:
    """Compute (uncompacted, compacted) session input tokens in O(1) arithmetic series."""
    turn_count = Decimal(turns)
    uncomp_in = turn_count * base_in + turn_growth * turn_count * (turn_count - ONE) / Decimal(2)
    if cap is None:
        return uncomp_in, uncomp_in
    if base_in >= cap:
        return uncomp_in, turn_count * cap
    if turn_growth == ZERO:
        return uncomp_in, turn_count * base_in
    crossover = int(((cap - base_in) / turn_growth).to_integral_value(rounding=ROUND_FLOOR)) + 1
    ramp_turns = min(turns, max(0, crossover))
    ramp_count = Decimal(ramp_turns)
    ramp_sum = ramp_count * base_in + turn_growth * ramp_count * (ramp_count - ONE) / Decimal(2)
    capped_sum = Decimal(turns - ramp_turns) * cap
    return uncomp_in, ramp_sum + capped_sum


def evaluate_llm_workload(item: Mapping[str, Any], months: int) -> tuple[dict[str, Any], dict[str, Decimal]]:
    """Evaluate one LLM workload's compaction, cache economics, and multi-month cost."""
    name = _name(item, "llm_workloads[]")
    _check_keys(item, _LLM_KEYS, f"llm_workloads[{name}]")
    turns = _int(item.get("turns", 1), f"{name}.turns", minimum=1, maximum=MAX_TURNS)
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

    uncomp_in, comp_in = _session_input_tokens(turns, base_in, turn_growth, cap)
    session_out = Decimal(turns) * out_per_turn
    eff_mult = ((ONE - hit) * write_mult + hit * read_mult) if hit is not None else ONE

    def _cost(in_toks: Decimal, mult: Decimal) -> Decimal:
        return (in_toks * mult * in_price + session_out * out_price) / ONE_MILLION

    monthly_uncomp = _cost(uncomp_in, eff_mult) * requests
    monthly_comp = _cost(comp_in, eff_mult) * requests
    monthly_uncached = _cost(comp_in, ONE) * requests
    monthly_comp_save = monthly_uncomp - monthly_comp
    monthly_cache_save = monthly_uncached - monthly_comp
    scale = _growth_sum(growth, months, f"{name}.monthly_growth")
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
        "monthly_uncompacted_usd": _money(monthly_uncomp),
        "monthly_compacted_usd": _money(monthly_comp),
        "monthly_compaction_savings_usd": _money(monthly_comp_save),
        "monthly_uncached_usd": _money(monthly_uncached),
        "monthly_cache_net_savings_usd": _money(monthly_cache_save),
        "horizon_usd": _money(monthly_comp * scale),
    }
    return summary, {
        "monthly": monthly_comp,
        "horizon": monthly_comp * scale,
        "comp_save": monthly_comp_save * scale,
        "cache_save": monthly_cache_save * scale,
    }


def _evaluate_cloud_item(raw: Any, months: int) -> CloudTotals:
    name = _name(raw, "cloud_items[]")
    _check_keys(raw, _CLOUD_KEYS, f"cloud_items[{name}]")
    monthly = _dec(raw.get("unit_price"), f"{name}.unit_price") * _dec(raw.get("units"), f"{name}.units")
    growth = _dec(raw.get("monthly_growth", 0), f"{name}.monthly_growth", allow_neg=True)
    horizon = monthly * _growth_sum(growth, months, f"{name}.monthly_growth")
    return CloudTotals(
        summary={
            "name": name,
            "monthly_usd": _money(monthly),
            "horizon_usd": _money(horizon),
            "monthly_growth": _ratio(growth),
        },
        monthly=monthly,
        horizon=horizon,
    )


def evaluate_scenario(payload: Mapping[str, Any], months: int) -> dict[str, Any]:
    """Evaluate a complete cloud + LLM TCO scenario JSON object across a month horizon."""
    valid_months = _int(months, "months", minimum=1, maximum=MAX_MONTHS)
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

    one_time_res: list[dict[str, str]] = []
    one_time_total = ZERO
    for raw in one_time_raw:
        name = _name(raw, "one_time_items[]")
        _check_keys(raw, _ONE_TIME_KEYS, f"one_time_items[{name}]")
        amount = _dec(raw.get("amount"), f"{name}.amount")
        one_time_res.append({"name": name, "amount_usd": _money(amount)})
        one_time_total += amount

    cloud_items = [_evaluate_cloud_item(raw, valid_months) for raw in cloud_raw]
    cloud_monthly = sum((item.monthly for item in cloud_items), ZERO)
    cloud_horizon = sum((item.horizon for item in cloud_items), ZERO)

    llm_res: list[dict[str, Any]] = []
    llm_monthly = llm_horizon = comp_save = cache_save = ZERO
    for raw in llm_raw:
        summary, contrib = evaluate_llm_workload(raw, valid_months)
        llm_res.append(summary)
        llm_monthly += contrib["monthly"]
        llm_horizon += contrib["horizon"]
        comp_save += contrib["comp_save"]
        cache_save += contrib["cache_save"]

    monthly_run = cloud_monthly + llm_monthly
    horizon_run = cloud_horizon + llm_horizon
    totals: dict[str, Any] = {
        "one_time_total_usd": _money(one_time_total),
        "cloud_monthly_usd": _money(cloud_monthly),
        "cloud_horizon_usd": _money(cloud_horizon),
        "llm_monthly_usd": _money(llm_monthly),
        "llm_horizon_usd": _money(llm_horizon),
        "monthly_total_usd": _money(monthly_run),
        "horizon_run_rate_usd": _money(horizon_run),
        "horizon_total_usd": _money(horizon_run + one_time_total),
        "compaction_horizon_savings_usd": _money(comp_save),
        "cache_horizon_net_savings_usd": _money(cache_save),
    }
    if p90 is not None:
        totals |= {
            "p90_spike_mult": _ratio(p90),
            "p90_monthly_total_usd": _money(monthly_run * p90),
            "p90_horizon_run_rate_usd": _money(horizon_run * p90),
            "p90_horizon_total_usd": _money(horizon_run * p90 + one_time_total),
        }
    return {
        "months": valid_months,
        "one_time_items": one_time_res,
        "cloud_items": [item.summary for item in cloud_items],
        "llm_workloads": llm_res,
        "totals": totals,
    }


def _read_bounded_scenario(source: str) -> str:
    limit = MAX_INPUT_BYTES + 1
    if source == "-":
        raw = bytes(sys.stdin.buffer.read(limit))
    else:
        path = Path(source)
        if path.is_symlink():
            raise ValueError(f"Refusing symlinked scenario file: {source}")
        with path.open("rb") as handle:
            raw = handle.read(limit)
    if len(raw) > MAX_INPUT_BYTES:
        raise ValueError(f"Scenario input exceeds {MAX_INPUT_BYTES} bytes limit")
    return raw.decode("utf-8")


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI arguments and evaluate a cloud + LLM TCO scenario."""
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
    if not 1 <= args.months <= MAX_MONTHS:
        parser.error(f"--months must be between 1 and {MAX_MONTHS}")
    try:
        raw = _read_bounded_scenario(args.scenario)
        report = evaluate_scenario(json.loads(raw, parse_float=Decimal), args.months)
    except ArithmeticError as error:
        msg = f"Decimal arithmetic overflow or invalid operation ({type(error).__name__})"
        sys.stderr.write((json.dumps({"ok": False, "error": msg}) if args.as_json else f"Error: {msg}") + "\n")
        return 1
    except (OSError, TypeError, ValueError, json.JSONDecodeError) as error:
        sys.stderr.write((json.dumps({"ok": False, "error": str(error)}) if args.as_json else f"Error: {error}") + "\n")
        return 1
    if args.as_json:
        sys.stdout.write(json.dumps(report, indent=2) + "\n")
    else:
        totals = report["totals"]
        p90_note = f" | P90 total ${totals['p90_horizon_total_usd']}" if "p90_horizon_total_usd" in totals else ""
        sys.stdout.write(
            f"FinOps TCO ({report['months']}mo): ${totals['monthly_total_usd']}/mo | "
            f"run-rate ${totals['horizon_run_rate_usd']} | one-time ${totals['one_time_total_usd']} "
            f"| total ${totals['horizon_total_usd']}{p90_note}\n"
        )
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
