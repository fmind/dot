"""Static repository checks for chezmoi rendering, Fish syntax, and shell templates."""

from __future__ import annotations

import argparse
import subprocess
import sys
import tempfile
from pathlib import Path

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


def check_fish(root: Path = ROOT) -> int:
    """Validate Fish syntax for plain scripts and rendered templates."""
    rc, fish_root = 0, root / "dot_config/fish"
    for path in sorted(fish_root.rglob("*.fish")):
        rc |= subprocess.run(
            ["fish", "--no-config", "--no-execute", "--", str(path)],  # noqa: S607
            timeout=30,
            check=False,
        ).returncode
    tmpls = sorted(fish_root.rglob("*.fish.tmpl"))
    if tmpls:
        with tempfile.TemporaryDirectory() as tmp:
            cfg, state = _init_isolated_chezmoi(root, tmp)
            for tmpl in tmpls:
                rendered = subprocess.run(
                    [  # noqa: S607
                        "chezmoi",
                        "execute-template",
                        "--source",
                        str(root),
                        "--config",
                        cfg,
                        "--persistent-state",
                        state,
                        "--file",
                        str(tmpl),
                    ],
                    stdin=subprocess.DEVNULL,
                    stdout=subprocess.PIPE,
                    timeout=30,
                    check=False,
                )
                if rendered.returncode:
                    rc |= rendered.returncode
                else:
                    rc |= subprocess.run(
                        ["fish", "--no-config", "--no-execute"],  # noqa: S607
                        input=rendered.stdout,
                        timeout=30,
                        check=False,
                    ).returncode
    return 1 if rc else 0


def check_shell_templates(root: Path = ROOT) -> int:
    """Lint managed shell blocks from configs/shell.yaml and any chezmoi shell templates with shellcheck."""
    import yaml

    rcfile = str(root / "dot_config/shellcheckrc")
    with tempfile.TemporaryDirectory() as tmp:
        src, rendered = str(root), []
        shell_spec = root / "configs/shell.yaml"
        if shell_spec.is_file():
            entries = yaml.safe_load(shell_spec.read_text(encoding="utf-8"))
            for entry in entries:
                target = str(entry["target"])
                is_sh = target != "~/.bashrc"
                stem = target.removeprefix("~/").lstrip(".").replace("/", "_")
                out = Path(tmp, f"{stem}{'.sh' if is_sh else '.bash'}")
                body = "\n".join(str(block["body"]) for block in entry["blocks"])
                out.write_text(body, encoding="utf-8")
                if is_sh:
                    subprocess.run(["shellcheck", "--rcfile", rcfile, "--shell=sh", str(out)], timeout=30, check=True)  # noqa: S607
                else:
                    rendered.append(str(out))
        tmpls = sorted(root.glob("run_*.sh.tmpl"))
        if tmpls:
            cfg, state = _init_isolated_chezmoi(root, tmp)
            for tmpl in tmpls:
                out = Path(tmp, tmpl.name.removesuffix(".tmpl"))
                res = subprocess.run(
                    [  # noqa: S607
                        "chezmoi",
                        "execute-template",
                        "--source",
                        src,
                        "--config",
                        cfg,
                        "--persistent-state",
                        state,
                        "--with-stdin",
                        "--file",
                        str(tmpl),
                    ],
                    stdin=subprocess.DEVNULL,
                    stdout=subprocess.PIPE,
                    timeout=30,
                    check=True,
                )
                out.write_bytes(res.stdout)
                rendered.append(str(out))
        if rendered:
            subprocess.run(["shellcheck", "--rcfile", rcfile, *rendered], timeout=30, check=True)  # noqa: S607
    return 0


def main() -> int:
    """Run one static repository check (chezmoi, fish, or shell-templates)."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("target", choices=("chezmoi", "fish", "shell-templates"))
    match parser.parse_args().target:
        case "chezmoi":
            return check_chezmoi()
        case "fish":
            return check_fish()
        case "shell-templates":
            return check_shell_templates()
        case _:
            return 2


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except subprocess.CalledProcessError as error:
        sys.exit(error.returncode)
