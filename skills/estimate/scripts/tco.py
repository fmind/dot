#!/usr/bin/env -S python3 -I
"""Compute exact Decimal cloud and LLM TCO, compaction, P90 spikes, and cache breakeven."""

import argparse
import contextlib
import json
import os
import stat
import sys
from collections.abc import Sequence
from decimal import ROUND_HALF_UP, Decimal, InvalidOperation, localcontext
from pathlib import Path
from typing import Any

MAX_MONTHS = 1200
MAX_TURNS = 1_000_000
MAX_INPUT_BYTES = 2 * 1024 * 1024
MAX_ABS = Decimal("1e20")
MAX_RESULT = Decimal("1e30")
ZERO = Decimal(0)
ONE = Decimal(1)
TWO = Decimal(2)
THOUSAND = Decimal(1000)
MILLION = Decimal(1_000_000)
DEF_WRITE = Decimal("1.25")
DEF_READ = Decimal("0.10")
SYSTEM_SYMLINKS = frozenset({"/var", "/etc"})

ROOT_KEYS = frozenset({"p90_spike_mult", "one_time_items", "cloud_items", "llm_workloads"})
ONE_TIME_KEYS = frozenset({"name", "amount"})
CLOUD_KEYS = frozenset({"name", "unit_price", "units", "monthly_growth"})
LLM_KEYS = frozenset(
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


class TCOError(ValueError):
    """Raised when a TCO scenario fails schema or math validation."""


def _reject_constant(token: str) -> Any:
    raise TCOError(f"value must be finite (got {token})")


def _check_keys(obj: dict[str, Any], allowed: frozenset[str], field: str) -> None:
    unknown = sorted(k for k in obj if k not in allowed)
    if unknown:
        raise TCOError(f"{field} has unknown key(s): {', '.join(unknown)}")


def _parse_dec(raw: Any, field: str, *, allow_neg: bool = False) -> Decimal:
    if raw is None or isinstance(raw, bool) or not isinstance(raw, (str, int, float)):
        raise TCOError(f"{field} must be a finite decimal number")
    text = raw.strip() if isinstance(raw, str) else str(raw)
    if not text:
        raise TCOError(f"{field} must be a finite decimal number")
    try:
        val = Decimal(text)
    except InvalidOperation as exc:
        raise TCOError(f"{field} must be a finite decimal number") from exc
    if not val.is_finite():
        raise TCOError(f"{field} must be a finite decimal number")
    if abs(val) > MAX_ABS:
        raise TCOError(f"{field} overflow: exceeds safe magnitude")
    if not allow_neg and val < ZERO:
        raise TCOError(f"{field} must be >= 0")
    return val


def _opt_dec(obj: dict[str, Any], key: str, default: Decimal, field: str, *, allow_neg: bool = False) -> Decimal:
    if key not in obj:
        return default
    return _parse_dec(obj[key], field, allow_neg=allow_neg)


def _decode_name(obj: dict[str, Any], field: str) -> str:
    raw = obj.get("name")
    if not isinstance(raw, str):
        raise TCOError(f"{field} must be a JSON object with non-empty string 'name'")
    stripped = str(raw).strip()
    if not stripped:
        raise TCOError(f"{field} must be a JSON object with non-empty string 'name'")
    return stripped


def _decode_array(raw: Any) -> list[Any]:
    if raw is None:
        return []
    if not isinstance(raw, list):
        raise TCOError("one_time_items, cloud_items, and llm_workloads must be a JSON array")
    return raw


def _decode_int(raw: Any, field: str, lo: int, hi: int) -> int:
    if isinstance(raw, bool) or not isinstance(raw, int):
        raise TCOError(f"{field} must be an integer >= {lo}")
    if raw < lo:
        raise TCOError(f"{field} must be an integer >= {lo}")
    if raw > hi:
        raise TCOError(f"{field} must be an integer <= {hi}")
    return raw


def _fmt(val: Decimal, places: int) -> str:
    if abs(val) > MAX_RESULT:
        raise TCOError("numeric overflow during calculation")
    quant = Decimal(10) ** -places
    rounded = val.quantize(quant, rounding=ROUND_HALF_UP)
    if rounded == ZERO:
        rounded = ZERO.quantize(quant)
    return f"{rounded:.{places}f}"


def _growth_sum(growth: Decimal, months: int, field: str) -> Decimal:
    if growth <= -ONE:
        raise TCOError(f"{field} must be > -1")
    if growth == ZERO:
        return Decimal(months)
    factor = (ONE + growth) ** months
    total = (factor - ONE) / growth
    if abs(total) > MAX_RESULT:
        raise TCOError(f"{field} overflow over {months} months")
    return total


def _session_input_tokens(
    turns: int, base_in: Decimal, turn_growth: Decimal, cap: Decimal | None
) -> tuple[Decimal, Decimal]:
    tc = Decimal(turns)
    uncomp = tc * base_in + (turn_growth * tc * (tc - ONE)) / TWO
    if cap is None:
        return uncomp, uncomp
    if base_in >= cap:
        return uncomp, tc * cap
    if turn_growth == ZERO:
        return uncomp, tc * base_in
    if base_in + turn_growth * (tc - ONE) <= cap:
        return uncomp, uncomp
    cross = int((cap - base_in) // turn_growth) + 1
    ramp_turns = min(turns, max(0, cross))
    rc = Decimal(ramp_turns)
    ramp_sum = rc * base_in + (turn_growth * rc * (rc - ONE)) / TWO
    return uncomp, ramp_sum + Decimal(turns - ramp_turns) * cap


def _cache_breakeven(write_mult: Decimal, read_mult: Decimal) -> tuple[Decimal | None, Decimal | None]:
    if read_mult >= ONE:
        return None, None
    if write_mult <= ONE:
        return ZERO, ZERO
    num = write_mult - ONE
    return num / (ONE - read_mult), num / (write_mult - read_mult)


def _eval_one_time(entries: list[Any]) -> tuple[list[dict[str, str]], Decimal]:
    items: list[dict[str, str]] = []
    total = ZERO
    for entry in entries:
        if not isinstance(entry, dict):
            raise TCOError("one_time_items[] must be a JSON object with non-empty string 'name'")
        name = _decode_name(entry, "one_time_items[]")
        _check_keys(entry, ONE_TIME_KEYS, f"one_time_items[{name}]")
        amt = _parse_dec(entry.get("amount"), f"{name}.amount")
        items.append({"name": name, "amount_usd": _fmt(amt, 2)})
        total += amt
    return items, total


def _eval_cloud(entries: list[Any], months: int) -> tuple[list[dict[str, str]], Decimal, Decimal]:
    items: list[dict[str, str]] = []
    monthly_total = horizon_total = ZERO
    for entry in entries:
        if not isinstance(entry, dict):
            raise TCOError("cloud_items[] must be a JSON object")
        name = _decode_name(entry, "cloud_items[]")
        _check_keys(entry, CLOUD_KEYS, f"cloud_items[{name}]")
        price = _parse_dec(entry.get("unit_price"), f"{name}.unit_price")
        units = _parse_dec(entry.get("units"), f"{name}.units")
        growth = _opt_dec(entry, "monthly_growth", ZERO, f"{name}.monthly_growth", allow_neg=True)
        scale = _growth_sum(growth, months, f"{name}.monthly_growth")
        monthly = price * units
        horizon = monthly * scale
        items.append(
            {
                "name": name,
                "monthly_usd": _fmt(monthly, 2),
                "horizon_usd": _fmt(horizon, 2),
                "monthly_growth": _fmt(growth, 4),
            }
        )
        monthly_total += monthly
        horizon_total += horizon
    return items, monthly_total, horizon_total


def _eval_one_llm(entry: Any, months: int) -> tuple[dict[str, Any], tuple[Decimal, Decimal, Decimal, Decimal]]:
    if not isinstance(entry, dict):
        raise TCOError("llm_workloads[] must be a JSON object")
    name = _decode_name(entry, "llm_workloads[]")
    _check_keys(entry, LLM_KEYS, f"llm_workloads[{name}]")
    turns = _decode_int(entry["turns"], f"{name}.turns", 1, MAX_TURNS) if "turns" in entry else 1
    base_in = _parse_dec(entry.get("base_input_tokens"), f"{name}.base_input_tokens")
    turn_growth = _opt_dec(entry, "turn_growth_tokens", ZERO, f"{name}.turn_growth_tokens")
    out_per_turn = _opt_dec(entry, "output_tokens", ZERO, f"{name}.output_tokens")
    hit: Decimal | None = None
    if entry.get("cache_hit_ratio") is not None:
        hit = _parse_dec(entry["cache_hit_ratio"], f"{name}.cache_hit_ratio")
        if hit > ONE:
            raise TCOError(f"{name}.cache_hit_ratio must be <= 1")
    write_mult = _opt_dec(entry, "cache_write_mult", DEF_WRITE, f"{name}.cache_write_mult")
    read_mult = _opt_dec(entry, "cache_read_mult", DEF_READ, f"{name}.cache_read_mult")
    in_price = _parse_dec(entry.get("input_per_1m"), f"{name}.input_per_1m")
    out_price = _parse_dec(entry.get("output_per_1m"), f"{name}.output_per_1m")
    requests = _parse_dec(entry.get("requests_per_month"), f"{name}.requests_per_month")
    cap: Decimal | None = None
    if entry.get("compaction_cap_tokens") is not None:
        cap = _parse_dec(entry["compaction_cap_tokens"], f"{name}.compaction_cap_tokens")
        if cap <= ZERO:
            raise TCOError(f"{name}.compaction_cap_tokens must be > 0")
    growth = _opt_dec(entry, "monthly_growth", ZERO, f"{name}.monthly_growth", allow_neg=True)
    uncomp_in, comp_in = _session_input_tokens(turns, base_in, turn_growth, cap)
    session_out = Decimal(turns) * out_per_turn
    eff_mult = ONE if hit is None else (ONE - hit) * write_mult + hit * read_mult
    unit_uncomp = (uncomp_in * eff_mult * in_price + session_out * out_price) / MILLION
    unit_comp = (comp_in * eff_mult * in_price + session_out * out_price) / MILLION
    unit_uncached = (comp_in * in_price + session_out * out_price) / MILLION
    m_uncomp, m_comp, m_uncached = unit_uncomp * requests, unit_comp * requests, unit_uncached * requests
    m_comp_save, m_cache_save = m_uncomp - m_comp, m_uncached - m_comp
    scale = _growth_sum(growth, months, f"{name}.monthly_growth")
    be_reads, be_ratio = _cache_breakeven(write_mult, read_mult)
    summary = {
        "name": name,
        "turns": turns,
        "cache_enabled": hit is not None,
        "uncompacted_input_tokens_per_session": _fmt(uncomp_in, 0),
        "compacted_input_tokens_per_session": _fmt(comp_in, 0),
        "output_tokens_per_session": _fmt(session_out, 0),
        "effective_input_multiplier": _fmt(eff_mult, 4),
        "cache_breakeven_reads_per_write": None if be_reads is None else _fmt(be_reads, 4),
        "cache_breakeven_hit_ratio": None if be_ratio is None else _fmt(be_ratio, 4),
        "cost_per_1k_requests_usd": _fmt(unit_comp * THOUSAND, 2),
        "monthly_uncompacted_usd": _fmt(m_uncomp, 2),
        "monthly_compacted_usd": _fmt(m_comp, 2),
        "monthly_compaction_savings_usd": _fmt(m_comp_save, 2),
        "monthly_uncached_usd": _fmt(m_uncached, 2),
        "monthly_cache_net_savings_usd": _fmt(m_cache_save, 2),
        "horizon_usd": _fmt(m_comp * scale, 2),
    }
    return summary, (m_comp, m_comp * scale, m_comp_save * scale, m_cache_save * scale)


def _check_regular_no_symlink(path: Path, label: str) -> None:
    try:
        st = path.lstat()
    except OSError as exc:
        raise TCOError(f"cannot read {label}: {path}") from exc
    if stat.S_ISLNK(st.st_mode):
        raise TCOError(f"refusing symlinked {label}: {path}")
    for parent in path.parents:
        if str(parent) in SYSTEM_SYMLINKS or (
            sys.platform == "darwin" and parent.parent == Path("/") and parent.name == "tmp"
        ):
            break
        if parent.is_symlink():
            raise TCOError(f"refusing symlinked ancestor for {label}: {parent}")
    if not stat.S_ISREG(st.st_mode):
        raise TCOError(f"{label} must be a regular file: {path}")


def _read_input(source: str) -> bytes:
    if source == "-":
        data = sys.stdin.buffer.read(MAX_INPUT_BYTES + 1)
    else:
        path = Path(source)
        _check_regular_no_symlink(path, "scenario file")
        try:
            with path.open("rb") as fh:
                data = fh.read(MAX_INPUT_BYTES + 1)
        except OSError as exc:
            raise TCOError(f"cannot read scenario file: {path}") from exc
    if len(data) > MAX_INPUT_BYTES:
        raise TCOError(f"scenario input exceeds {MAX_INPUT_BYTES} bytes limit")
    return bytes(data)


def evaluate_scenario(raw: bytes, months: int) -> dict[str, Any]:
    """Evaluate a complete cloud + LLM TCO scenario JSON payload."""
    if not (1 <= months <= MAX_MONTHS):
        raise TCOError(f"months must be between 1 and {MAX_MONTHS}")
    try:
        doc = json.loads(raw.decode("utf-8"), parse_constant=_reject_constant)
    except (UnicodeDecodeError, json.JSONDecodeError) as exc:
        raise TCOError(f"invalid JSON scenario: {exc}") from exc
    if not isinstance(doc, dict):
        raise TCOError("scenario root must be a JSON object")
    _check_keys(doc, ROOT_KEYS, "scenario")
    with localcontext() as ctx:
        ctx.prec = 50
        ctx.rounding = ROUND_HALF_UP
        try:
            p90: Decimal | None = None
            if doc.get("p90_spike_mult") is not None:
                p90 = _parse_dec(doc["p90_spike_mult"], "p90_spike_mult")
                if p90 < ONE:
                    raise TCOError("p90_spike_mult must be >= 1")
            one_time_items, one_time_total = _eval_one_time(_decode_array(doc.get("one_time_items")))
            c_items, c_monthly, c_horizon = _eval_cloud(_decode_array(doc.get("cloud_items")), months)
            llm_items: list[dict[str, Any]] = []
            llm_m = llm_h = comp_save = cache_save = ZERO
            for entry in _decode_array(doc.get("llm_workloads")):
                item, (m, h, cs, ca) = _eval_one_llm(entry, months)
                llm_items.append(item)
                llm_m += m
                llm_h += h
                comp_save += cs
                cache_save += ca
            monthly_run = c_monthly + llm_m
            horizon_run = c_horizon + llm_h
            totals: dict[str, str] = {
                "one_time_total_usd": _fmt(one_time_total, 2),
                "cloud_monthly_usd": _fmt(c_monthly, 2),
                "cloud_horizon_usd": _fmt(c_horizon, 2),
                "llm_monthly_usd": _fmt(llm_m, 2),
                "llm_horizon_usd": _fmt(llm_h, 2),
                "monthly_total_usd": _fmt(monthly_run, 2),
                "horizon_run_rate_usd": _fmt(horizon_run, 2),
                "horizon_total_usd": _fmt(horizon_run + one_time_total, 2),
                "compaction_horizon_savings_usd": _fmt(comp_save, 2),
                "cache_horizon_net_savings_usd": _fmt(cache_save, 2),
            }
            if p90 is not None:
                totals["p90_spike_mult"] = _fmt(p90, 4)
                totals["p90_monthly_total_usd"] = _fmt(monthly_run * p90, 2)
                totals["p90_horizon_run_rate_usd"] = _fmt(horizon_run * p90, 2)
                totals["p90_horizon_total_usd"] = _fmt(horizon_run * p90 + one_time_total, 2)
            return {
                "months": months,
                "one_time_items": one_time_items,
                "cloud_items": c_items,
                "llm_workloads": llm_items,
                "totals": totals,
            }
        except InvalidOperation as exc:
            raise TCOError("numeric overflow during calculation") from exc


def _parse_months(value: str) -> int:
    try:
        num = int(value)
    except ValueError as exc:
        raise argparse.ArgumentTypeError(f"months must be between 1 and {MAX_MONTHS}") from exc
    if not (1 <= num <= MAX_MONTHS):
        raise argparse.ArgumentTypeError(f"months must be between 1 and {MAX_MONTHS}")
    return num


def main(argv: Sequence[str] | None = None) -> int:
    """Parse CLI flags, evaluate the scenario, and emit text or JSON."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False)
    parser.add_argument("scenario", help="JSON scenario path or '-' for stdin")
    parser.add_argument("--months", type=_parse_months, default=12, help="Horizon length in months (1-1200)")
    parser.add_argument("--json", action="store_true", help="Emit structured JSON")
    try:
        args = parser.parse_args(argv)
        rep = evaluate_scenario(_read_input(args.scenario), args.months)
        if args.json:
            sys.stdout.write(json.dumps(rep) + "\n")
        else:
            tot = rep["totals"]
            p90_note = f" | P90 total ${tot['p90_horizon_total_usd']}" if "p90_horizon_total_usd" in tot else ""
            sys.stdout.write(
                f"FinOps TCO ({rep['months']}mo): ${tot['monthly_total_usd']}/mo | "
                f"run-rate ${tot['horizon_run_rate_usd']} | one-time ${tot['one_time_total_usd']} | "
                f"total ${tot['horizon_total_usd']}{p90_note}\n"
            )
        sys.stdout.flush()
    except BrokenPipeError:
        if sys.stdout is not None and sys.stdout is sys.__stdout__:
            with contextlib.suppress(OSError, ValueError), Path(os.devnull).open("wb") as devnull:
                os.dup2(devnull.fileno(), sys.stdout.fileno())
        return 0
    except KeyboardInterrupt:
        return 130
    except TCOError as exc:
        sys.stderr.write(f"error: {exc}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
