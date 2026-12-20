"""Static repository checks for chezmoi rendering, shell.yaml blocks, and mise audit."""

from __future__ import annotations

import argparse
import json
import os
import subprocess
import sys
import tempfile
from pathlib import Path

import yaml

from dot_tasks import ROOT


def _init_isolated_chezmoi(root: Path, tmp: str) -> tuple[str, str]:
    cfg, state = f"{tmp}/chezmoi.toml", f"{tmp}/state.boltdb"
    # Separate state also prevents parallel validation from locking the live workstation.
    subprocess.run(
        [  # noqa: S607
            "chezmoi",
            "init",
            "--source",
            str(root),
            "--config-path",
            cfg,
            "--persistent-state",
            state,
            "--promptDefaults",
        ],
        cwd=root,
        stdin=subprocess.DEVNULL,
        timeout=60,
        check=True,
    )
    return cfg, state


def check_chezmoi(root: Path = ROOT) -> int:
    """Render the chezmoi source tree into an isolated destination and state DB."""
    with tempfile.TemporaryDirectory() as tmp:
        dest = Path(tmp, "dest")
        dest.mkdir()
        cfg, state = _init_isolated_chezmoi(root, tmp)
        subprocess.run(
            [  # noqa: S607
                "chezmoi",
                "apply",
                "--dry-run",
                "--force",
                "--source",
                str(root),
                "--destination",
                str(dest),
                "--config",
                cfg,
                "--persistent-state",
                state,
            ],
            cwd=root,
            stdin=subprocess.DEVNULL,
            timeout=60,
            check=True,
        )
    return 0


def check_shell_yaml(root: Path = ROOT) -> int:
    """Lint managed shell blocks from configs/shell.yaml with shellcheck."""
    rcfile = str(root / "dot_config/shellcheckrc")
    shell_spec = root / "configs/shell.yaml"
    if not shell_spec.is_file():
        return 0
    entries = yaml.safe_load(shell_spec.read_text(encoding="utf-8"))
    with tempfile.TemporaryDirectory() as tmp:
        bash_files: list[str] = []
        for entry in entries:
            target = str(entry["target"])
            is_sh = target != "~/.bashrc"
            stem = target.removeprefix("~/").lstrip(".").replace("/", "_")
            out = Path(tmp, f"{stem}{'.sh' if is_sh else '.bash'}")
            out.write_text("\n".join(str(block["body"]) for block in entry["blocks"]), encoding="utf-8")
            if is_sh:
                subprocess.run(["shellcheck", "--rcfile", rcfile, "--shell=sh", str(out)], timeout=30, check=True)  # noqa: S607
            else:
                bash_files.append(str(out))
        if bash_files:
            subprocess.run(["shellcheck", "--rcfile", rcfile, *bash_files], timeout=30, check=True)  # noqa: S607
    return 0


def check_mise_audit(root: Path = ROOT) -> int:
    """Audit repo and global mise locks, warning on unfixed advisories and failing on fixable ones."""
    targets = (
        ("repo", ["mise", "audit", "--no-global", "--json"], None),
        (
            "global",
            ["mise", "audit", "--json"],
            {
                "MISE_CONFIG_DIR": str(root / "dot_config/mise"),
                "MISE_GLOBAL_CONFIG_FILE": str(root / "dot_config/mise/config.toml"),
            },
        ),
    )

    fixed: list[str] = []
    for label, cmd, extra_env in targets:
        env = None if extra_env is None else os.environ | extra_env
        result = subprocess.run(cmd, cwd=root, env=env, capture_output=True, text=True, timeout=120, check=False)
        if result.returncode not in (0, 1):
            sys.stderr.write(f"mise audit ({label}): exit {result.returncode}: {result.stderr.strip()}\n")
            return 1
        try:
            payload = json.loads(result.stdout)
        except json.JSONDecodeError as error:
            sys.stderr.write(f"mise audit ({label}): invalid JSON: {error}\n")
            return 1
        vulns = payload.get("vulnerabilities")
        if not isinstance(vulns, list):
            sys.stderr.write(f"mise audit ({label}): missing vulnerabilities list\n")
            return 1
        for vuln in vulns:
            desc = f"{label}: {vuln.get('tool')} {vuln.get('version')} {vuln.get('id')}"
            if vuln.get("fixed"):
                fixed.append(f"{desc} fixed in {vuln['fixed']}")
            else:
                sys.stderr.write(f"warn: {desc} (unfixed)\n")
    if fixed:
        sys.stderr.write("".join(f"fail: {item}\n" for item in fixed))
        return 1
    return 0


def main() -> int:
    """Run one static repository check (chezmoi, shell-yaml, or mise-audit)."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("target", choices=("chezmoi", "shell-yaml", "mise-audit"))
    match parser.parse_args().target:
        case "chezmoi":
            return check_chezmoi()
        case "shell-yaml":
            return check_shell_yaml()
        case "mise-audit":
            return check_mise_audit()
        case _:
            return 2


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except subprocess.CalledProcessError as error:
        sys.exit(error.returncode)
