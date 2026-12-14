"""Static repository checks for chezmoi rendering, Fish syntax, and shell templates."""

from __future__ import annotations

import argparse
import subprocess
import sys
import tempfile
from pathlib import Path

ROOT = Path(__file__).resolve().parents[2]


def check_chezmoi(root: Path = ROOT) -> int:
    """Render the chezmoi source tree into an isolated destination and state DB."""
    with tempfile.TemporaryDirectory() as tmp:
        src = str(root)
        cfg, state, dest = f"{tmp}/chezmoi.toml", f"{tmp}/state.boltdb", Path(tmp, "dest")
        dest.mkdir()
        # Separate state also prevents parallel validation from locking the live workstation.
        subprocess.run(
            ["chezmoi", "init", "--source", src, "--config-path", cfg, "--persistent-state", state, "--promptDefaults"],  # noqa: S607
            cwd=root,
            check=True,
        )
        subprocess.run(
            [  # noqa: S607
                "chezmoi",
                "apply",
                "--dry-run",
                "--force",
                "--source",
                src,
                "--destination",
                str(dest),
                "--config",
                cfg,
                "--persistent-state",
                state,
            ],
            cwd=root,
            check=True,
        )
    return 0


def check_fish(root: Path = ROOT) -> int:
    """Validate Fish syntax for plain scripts and rendered templates."""
    rc, fish_root = 0, root / "dot_config/fish"
    for path in sorted(fish_root.rglob("*.fish")):
        rc |= subprocess.run(["fish", "--no-config", "--no-execute", "--", str(path)], check=False).returncode  # noqa: S607
    for tmpl in sorted(fish_root.rglob("*.fish.tmpl")):
        rendered = subprocess.run(
            ["chezmoi", "execute-template", "--source", str(root), "--file", str(tmpl)],  # noqa: S607
            stdout=subprocess.PIPE,
            check=False,
        )
        if rendered.returncode:
            rc |= rendered.returncode
        else:
            rc |= subprocess.run(
                ["fish", "--no-config", "--no-execute"],  # noqa: S607
                input=rendered.stdout,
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
                is_sh = target == "~/.profile"
                stem = target.removeprefix("~/").lstrip(".").replace("/", "_")
                out = Path(tmp, f"{stem}{'.sh' if is_sh else '.bash'}")
                body = "\n".join(str(block["body"]) for block in entry["blocks"])
                out.write_text(body, encoding="utf-8")
                if is_sh:
                    subprocess.run(["shellcheck", "--rcfile", rcfile, "--shell=sh", str(out)], check=True)  # noqa: S607
                else:
                    rendered.append(str(out))
        for tmpl in sorted(root.glob("run_*.sh.tmpl")):
            out = Path(tmp, tmpl.name.removesuffix(".tmpl"))
            res = subprocess.run(
                ["chezmoi", "execute-template", "--source", src, "--with-stdin", "--file", str(tmpl)],  # noqa: S607
                stdin=subprocess.DEVNULL,
                stdout=subprocess.PIPE,
                check=True,
            )
            out.write_bytes(res.stdout)
            rendered.append(str(out))
        if rendered:
            subprocess.run(["shellcheck", "--rcfile", rcfile, *rendered], check=True)  # noqa: S607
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
    return 2


if __name__ == "__main__":
    try:
        raise SystemExit(main())
    except subprocess.CalledProcessError as error:
        sys.exit(error.returncode)
