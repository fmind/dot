"""Run uv lock, sync, ty check, audit, and upgrade against the standalone decision PEP 723 script.

Stages temp copies under `decision` + `decision.lock` because chezmoi's `executable_` source
prefix differs from the deployed filename that `uv --script` expects for sibling lock resolution.
"""

from __future__ import annotations

import argparse
import os
import shutil
import subprocess
import sys
import tempfile
from pathlib import Path

from dot_tasks import ROOT
from fmind_dot.private_files import write_atomic_file
from fmind_dot.process import sigterm_as_keyboard_interrupt

_SCRIPT_SRC = ROOT / "dot_local/bin/executable_decision"
_LOCK_SRC = ROOT / "dot_local/bin/decision.lock"
_CHECK_STAGE_DIR = ROOT / ".ty_cache/decision"


def _stage_files(stage_dir: Path, *, include_lock: bool) -> tuple[Path, Path]:
    stage_dir.mkdir(parents=True, exist_ok=True, mode=0o700)
    script, lock = stage_dir / "decision", stage_dir / "decision.lock"
    write_atomic_file(script, _SCRIPT_SRC.read_bytes(), mode=0o700)
    if include_lock:
        write_atomic_file(lock, _LOCK_SRC.read_bytes(), mode=0o600)
    return script, lock


def _run(
    cmd: list[str], *, env: dict[str, str] | None = None, capture: bool = False
) -> subprocess.CompletedProcess[str]:
    return subprocess.run(  # noqa: S603 - fixed uv/ty commands on local temp copies
        cmd,
        cwd=ROOT,
        env=env,
        stdin=subprocess.DEVNULL,
        capture_output=capture,
        text=True,
        check=True,
        timeout=300,
    )


def run_action(action: str) -> None:
    """Stage executable_decision + decision.lock and run the requested uv/ty gate."""
    if action == "check":
        # Reuse one deterministic staging dir so `uv sync --script` reuses a single cached venv.
        script, _ = _stage_files(_CHECK_STAGE_DIR, include_lock=True)
        _run(["uv", "lock", "--check", "--no-config", "--script", str(script)])
        _run(["uv", "sync", "--locked", "--quiet", "--no-config", "--script", str(script)])
        py = _run(["uv", "python", "find", "--no-config", "--script", str(script)], capture=True).stdout.strip()
        _run(
            [
                "uv",
                "run",
                "--locked",
                "--project",
                "dot",
                "ty",
                "check",
                "--project",
                "dot",
                "--python",
                py,
                str(script),
            ]
        )
        return
    with tempfile.TemporaryDirectory(prefix="dot-decision-") as raw_dir:
        tmp = Path(raw_dir)
        script, lock = tmp / "decision", tmp / "decision.lock"
        shutil.copy2(_SCRIPT_SRC, script)
        if _LOCK_SRC.exists() or action == "audit":
            shutil.copy2(_LOCK_SRC, lock)
        if action == "audit":
            _run(
                [
                    "uv",
                    "audit",
                    "--preview-features",
                    "audit-command",
                    "--locked",
                    "--no-config",
                    "--script",
                    str(script),
                ]
            )
        elif action == "lock":
            _run(["uv", "lock", "--no-config", "--script", str(script)])
            write_atomic_file(_LOCK_SRC, lock.read_bytes(), mode=0o644)
        elif action == "upgrade":
            env = {**os.environ, "UV_MALWARE_CHECK": "1"}
            _run(
                [
                    "uv",
                    "sync",
                    "--upgrade",
                    "--quiet",
                    "--preview-features",
                    "malware-check",
                    "--no-config",
                    "--script",
                    str(script),
                ],
                env=env,
            )
            write_atomic_file(_LOCK_SRC, lock.read_bytes(), mode=0o644)


def main(argv: list[str] | None = None) -> int:
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("action", choices=("check", "audit", "lock", "upgrade"))
    try:
        with sigterm_as_keyboard_interrupt():
            run_action(parser.parse_args(argv).action)
    except KeyboardInterrupt:
        return 130
    except (OSError, subprocess.SubprocessError) as error:
        sys.stderr.write(f"decision_script: {error}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
