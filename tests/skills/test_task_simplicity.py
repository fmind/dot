"""Exercise generated task scopes and shell-free argument forwarding."""

import json
import os
import shlex
import shutil
import subprocess
import sys
import tomllib
from pathlib import Path

import pytest
import yaml

from repo_helpers import ROOT

# These tests run repository hooks through mise shims, which resolve tools from the real HOME.
pytestmark = pytest.mark.real_home

STARTERS = {
    "python": "skills/python/references/foundation/templates/mise.toml",
    "terraform": "skills/infra/references/opentofu/templates/mise.toml",
    "docs": "skills/docs/references/site/templates/mise.toml",
}
DOCS_STARTERS = ("skills/docs/references/site/templates/mise.toml",)
# A hung task must fail its own test instead of consuming the CI job limit.
TIMEOUT_SECONDS = 120


def _toml_value(value: object) -> str:
    if isinstance(value, dict):
        pairs = ", ".join(f"{json.dumps(k)} = {_toml_value(v)}" for k, v in value.items())
        return "{ " + pairs + " }"
    if isinstance(value, list):
        return "[" + ", ".join(_toml_value(item) for item in value) + "]"
    return json.dumps(value)


def materialize(root: Path, starter: str, prefix: str = "") -> dict[str, str]:
    config = tomllib.loads((ROOT / STARTERS.get(starter, starter)).read_text())
    lines = ["[settings.task]", "run_auto_install = false", "[vars]"]
    lines.extend(f"{key} = {_toml_value(value)}" for key, value in config.get("vars", {}).items())
    for name, task in config["tasks"].items():
        if not name.startswith(prefix):
            continue
        lines.append(f"[tasks.{json.dumps(name)}]")
        lines.extend(f"{key} = {_toml_value(value)}" for key, value in task.items())
    (root / "mise.toml").write_text("\n".join(lines))
    mise = shutil.which("mise")
    assert mise is not None
    return {
        "PATH": os.pathsep.join([str(Path(mise).parent), str(Path(sys.executable).parent), os.defpath]),
        "HOME": str(root),
        "MISE_CONFIG_DIR": str(root / "config"),
        "MISE_STATE_DIR": str(root / "mise-state"),
        "MISE_TRUSTED_CONFIG_PATHS": str(root),
    }


def _route_uv_to_ruff(root: Path, env: dict[str, str]) -> None:
    """Shim `uv run ... ruff ARGS` to the locked dot venv Ruff so hooks run without network."""
    bin_dir = root / "bin"
    bin_dir.mkdir()
    ruff = ROOT / "dot/.venv/bin/ruff"
    assert ruff.is_file()
    uv = bin_dir / "uv"
    uv.write_text(
        "#!/usr/bin/env python3\nimport os, sys\n"
        'os.execv(os.environ["RUFF_BIN"], [os.environ["RUFF_BIN"], *sys.argv[sys.argv.index("ruff") + 1 :]])\n'
    )
    uv.chmod(0o755)
    env.update({"PATH": f"{bin_dir}:{env['PATH']}", "RUFF_BIN": str(ruff)})


def run(root: Path, env: dict[str, str], *args: str) -> subprocess.CompletedProcess[str]:
    return subprocess.run(args, cwd=root, env=env, capture_output=True, text=True, check=False, timeout=TIMEOUT_SECONDS)


@pytest.mark.parametrize("starter", STARTERS)
def test_starter_task_graph_validates(tmp_path: Path, starter: str) -> None:
    # The whole template, not a task subset: mise checks every task, dependency, and setting.
    starter_path = ROOT / STARTERS[starter]
    config = tomllib.loads(starter_path.read_text(encoding="utf-8"))
    check_cmds = config["tasks"]["check"]["run"]
    assert isinstance(check_cmds, list)
    assert "mise lock --check" in check_cmds
    assert any(cmd.startswith("betterleaks dir .") for cmd in check_cmds)
    assert "check:actions:online" in config["tasks"]
    assert "check:leaks:full" in config["tasks"]
    assert "check:local" not in config["tasks"]
    if starter == "docs":
        assert any(cmd.startswith("lychee ") for cmd in check_cmds)
        assert "typos" in check_cmds
        assert "uv audit" in config["tasks"]["check:network"]["run"]
        assert "python" in config["tools"]
    else:
        assert not any(cmd.startswith("lychee ") or cmd == "typos" for cmd in check_cmds)
    shutil.copy2(starter_path, tmp_path / "mise.toml")
    mise = shutil.which("mise")
    assert mise is not None
    env = {
        "PATH": os.pathsep.join([str(Path(mise).parent), os.defpath]),
        "HOME": str(tmp_path),
        "MISE_CONFIG_DIR": str(tmp_path / "config"),
        "MISE_STATE_DIR": str(tmp_path / "mise-state"),
        "MISE_TRUSTED_CONFIG_PATHS": str(tmp_path),
    }
    result = run(tmp_path, env, "mise", "tasks", "validate")
    assert result.returncode == 0, result.stdout + result.stderr


def test_trivy_template_parity() -> None:
    import yaml

    workstation = yaml.safe_load((ROOT / "dot_config/trivy/trivy.yaml").read_text(encoding="utf-8"))
    template = yaml.safe_load(
        (ROOT / "skills/code-security/references/trivy/templates/trivy.yaml").read_text(encoding="utf-8")
    )
    assert workstation == template


def test_cliff_template_parity_and_cli(tmp_path: Path) -> None:
    cliff_template = ROOT / "skills/git-delivery/templates/cliff.toml"
    cliff_cfg = tomllib.loads(cliff_template.read_text(encoding="utf-8"))
    dot_cliff_cfg = tomllib.loads((ROOT / "dot_config/git-cliff/cliff.toml").read_text(encoding="utf-8"))
    assert cliff_cfg["changelog"] == dot_cliff_cfg["changelog"]
    assert cliff_cfg["bump"] == dot_cliff_cfg["bump"]
    assert cliff_cfg["git"]["protect_breaking_commits"] is True
    assert cliff_cfg["git"]["tag_pattern"] == dot_cliff_cfg["git"]["tag_pattern"]

    # Both cliff.toml files stay plain-text (zero emojis) and byte-aligned.
    assert cliff_cfg["git"]["commit_parsers"] == dot_cliff_cfg["git"]["commit_parsers"]
    for parser in cliff_cfg["git"]["commit_parsers"]:
        group = str(parser.get("group", ""))
        assert group.isascii(), f"non-ASCII/emoji group heading in cliff.toml: {group!r}"

    git_cliff = subprocess.check_output(["mise", "which", "git-cliff"], cwd=ROOT, text=True, timeout=60).strip()
    env = {
        "PATH": os.pathsep.join([str(Path(git_cliff).parent), os.defpath]),
        "HOME": str(tmp_path),
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_AUTHOR_NAME": "Fixture Author",
        "GIT_AUTHOR_EMAIL": "fixture@example.com",
        "GIT_COMMITTER_NAME": "Fixture Author",
        "GIT_COMMITTER_EMAIL": "fixture@example.com",
    }
    assert run(tmp_path, env, "git", "init", "-q", "-b", "main").returncode == 0
    shutil.copy2(cliff_template, tmp_path / "cliff.toml")
    changelog = tmp_path / "CHANGELOG.md"
    changelog.write_text("# Changelog\n\nAll notable changes to this project are documented in this file.\n")
    assert run(tmp_path, env, "git", "add", "cliff.toml", "CHANGELOG.md").returncode == 0
    assert run(tmp_path, env, "git", "commit", "-q", "-m", "feat: initial release").returncode == 0
    assert run(tmp_path, env, "git", "commit", "-q", "--allow-empty", "-m", "chore(release): v0.0.0").returncode == 0

    bumped = run(tmp_path, env, git_cliff, "--bumped-version")
    assert bumped.returncode == 0, bumped.stderr
    assert bumped.stdout.strip() == "v0.1.0"

    prepend = run(tmp_path, env, git_cliff, "--unreleased", "--tag", "v0.1.0", "--prepend", "CHANGELOG.md")
    assert prepend.returncode == 0, prepend.stderr
    content = changelog.read_text(encoding="utf-8")
    assert content.count("# Changelog") == 1
    assert "## [0.1.0]" in content
    assert "- Initial release" in content
    assert "v0.0.0" not in content


@pytest.mark.parametrize("starter", STARTERS)
def test_secret_scan_covers_untracked_files(tmp_path: Path, starter: str) -> None:
    config = tomllib.loads((ROOT / STARTERS[starter]).read_text(encoding="utf-8"))
    leak_cmd = next(cmd for cmd in config["tasks"]["check"]["run"] if cmd.startswith("betterleaks dir ."))
    betterleaks = subprocess.check_output(["mise", "which", "betterleaks"], cwd=ROOT, text=True, timeout=60).strip()
    env = {
        "PATH": os.pathsep.join([str(Path(betterleaks).parent), os.defpath]),
        "HOME": str(tmp_path),
        "GIT_CONFIG_NOSYSTEM": "1",
        "GIT_CONFIG_GLOBAL": os.devnull,
    }
    assert run(tmp_path, env, "git", "init", "-q").returncode == 0
    (tmp_path / ".betterleaks.toml").write_text(
        '[[rules]]\nid = "fixture"\ndescription = "Synthetic fixture"\nregex = "fixture-credential-[0-9]+"\n'
    )
    assert run(tmp_path, env, "sh", "-c", leak_cmd).returncode == 0
    secret = tmp_path / "untracked.txt"
    secret.write_text("fixture-credential-12345\n")
    untracked = run(tmp_path, env, "sh", "-c", leak_cmd)
    assert untracked.returncode != 0
    assert "fixture-credential-12345" not in untracked.stdout + untracked.stderr


def test_python_staged_formatters_preserve_file_arguments(tmp_path: Path) -> None:
    env = materialize(tmp_path, "python")
    _route_uv_to_ruff(tmp_path, env)
    selected = tmp_path / "chosen space ' ; $(touch injected).py"
    unrelated = tmp_path / "unrelated.py"
    text = "import sys\nimport os\nx=1\n"
    selected.write_text(text)
    unrelated.write_text(text)
    hooks = yaml.safe_load((ROOT / "skills/python/references/foundation/templates/lefthook.yml").read_text())[
        "pre-commit"
    ]["jobs"]
    formatters = [hook for hook in hooks if "*.py" in hook.get("glob", "")]
    assert len(formatters) == 2
    for hook in formatters:
        assert "{staged_files}" in hook["run"]
        assert hook["stage_fixed"] is True
        cmd = hook["run"].replace("{staged_files}", shlex.quote(selected.name))
        result = run(tmp_path, env, "sh", "-c", cmd)
        assert result.returncode == 0, result.stderr
    assert selected.read_text() == "import os\nimport sys\n\nx = 1\n"
    assert unrelated.read_text() == text
    assert not (tmp_path / "injected").exists()
    selected.write_text("invalid (\n")
    assert run(tmp_path, env, "mise", "run", "format").returncode != 0


@pytest.mark.parametrize(
    ("task", "tool", "match_key", "match_val", "rel_dir", "sel_name", "unrel_name", "source", "run_all"),
    [
        (
            "format:python",
            None,
            "glob",
            "**/*.py",
            "",
            "chosen space ' ; $(touch injected).py",
            "unrelated.py",
            "import os\nx=1\n",
            True,
        ),
        (
            "format:lua",
            "stylua",
            "glob",
            "**/*.lua",
            "dot_config/nvim",
            "selected space.lua",
            "unrelated.lua",
            "local x={1,2,3}\n",
            True,
        ),
        (
            "format:typst",
            "typstyle",
            "glob",
            "**/*.typ",
            "",
            "selected space ' ; $(touch injected).typ",
            "unrelated.typ",
            "#let  x=1+2\n",
            False,
        ),
        (
            "format:shell",
            "shfmt",
            "name",
            "format shell scripts",
            "",
            "run_selected space ' ; $(touch injected).sh",
            "run_unrelated.sh",
            "#!/bin/sh\nprintf   '%s\\n'   hello\n",
            True,
        ),
    ],
    ids=["python", "lua", "typst", "shell"],
)
def test_repository_lefthook_formatters_preserve_unselected_files(
    tmp_path: Path,
    task: str,
    tool: str | None,
    match_key: str,
    match_val: str,
    rel_dir: str,
    sel_name: str,
    unrel_name: str,
    source: str,
    run_all: bool,
) -> None:
    env = materialize(tmp_path, "mise.toml", prefix=task)
    if tool is None:
        _route_uv_to_ruff(tmp_path, env)
    else:
        tool_bin = subprocess.check_output(["mise", "which", tool], cwd=ROOT, text=True, timeout=60).strip()
        env["PATH"] = f"{Path(tool_bin).parent}:{env['PATH']}"
    target_dir = tmp_path / rel_dir if rel_dir else tmp_path
    target_dir.mkdir(parents=True, exist_ok=True)
    selected, unrelated = target_dir / sel_name, target_dir / unrel_name
    selected.write_text(source)
    unrelated.write_text(source)

    hooks = yaml.safe_load((ROOT / "lefthook.yml").read_text())["pre-commit"]["jobs"]
    matched = [h for h in hooks if match_val in str(h.get(match_key, ""))]
    assert matched
    for hook in matched:
        assert hook["run"].endswith(" {staged_files}")
        assert hook["stage_fixed"] is True
        if task == "format:typst":
            assert "fmind.typ" in hook.get("exclude", "")
        if task == "format:shell":
            shell_scripts = tomllib.loads((ROOT / "mise.toml").read_text())["vars"]["shell_scripts"].split()
            assert hook["glob"] == "{" + ",".join(shell_scripts) + "}"
        staged_arg = str(selected.relative_to(tmp_path))
        result = run(tmp_path, env, "sh", "-c", hook["run"].replace("{staged_files}", shlex.quote(staged_arg)))
        assert result.returncode == 0, result.stderr
    assert selected.read_text() != source
    assert unrelated.read_text() == source
    assert not (tmp_path / "injected").exists()
    if run_all:
        if task == "format:shell":
            (tmp_path / "install.sh").write_text(source)
            (tmp_path / "dot_local/bin").mkdir(parents=True)
            (tmp_path / "dot_local/bin/executable_nvim-tty").write_text(source)
            (tmp_path / "dot_local/libexec/systemd").mkdir(parents=True)
            (tmp_path / "dot_local/libexec/executable_fixture").write_text(source)
            (tmp_path / "dot_local/libexec/systemd/executable_fixture").write_text(source)
        assert run(tmp_path, env, "mise", "run", task).returncode == 0
        assert unrelated.read_text() != source


def test_terraform_formatter_forwards_files_and_failures(tmp_path: Path) -> None:
    env = materialize(tmp_path, "terraform")
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    for name in ("tofu", "dprint"):
        stub = bin_dir / name
        stub.write_text(
            "#!/usr/bin/env python3\nimport json, os, sys\nfrom pathlib import Path\n"
            f'Path("{name}_args.json").write_text(json.dumps(sys.argv[1:]))\n'
            f'sys.exit(int(os.environ.get("{name.upper()}_EXIT", "0")))\n'
        )
        stub.chmod(0o755)
    env["PATH"] = f"{bin_dir}:{env['PATH']}"
    hooks = yaml.safe_load((ROOT / "skills/infra/references/opentofu/templates/lefthook.yml").read_text())[
        "pre-commit"
    ]["jobs"]
    tofu_hook = next(hook for hook in hooks if hook.get("name") == "format OpenTofu")
    assert tofu_hook["stage_fixed"] is True
    selected = "selected space.tf"
    cmd = tofu_hook["run"].replace("{staged_files}", shlex.quote(selected))
    assert run(tmp_path, env, "sh", "-c", cmd).returncode == 0
    assert json.loads((tmp_path / "tofu_args.json").read_text()) == ["fmt", "-recursive", selected]
    assert run(tmp_path, env, "mise", "run", "format").returncode == 0
    assert json.loads((tmp_path / "tofu_args.json").read_text()) == ["fmt", "-recursive"]
    assert json.loads((tmp_path / "dprint_args.json").read_text()) == ["fmt", "--allow-no-files"]
    env["TOFU_EXIT"] = "1"
    assert run(tmp_path, env, "sh", "-c", cmd).returncode != 0


@pytest.mark.parametrize("starter_path", DOCS_STARTERS)
def test_docs_serve_starters_validate_and_honor_port_override(tmp_path: Path, starter_path: str) -> None:
    shutil.copy2(ROOT / starter_path, tmp_path / "mise.toml")
    mise = shutil.which("mise")
    assert mise is not None
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    uv = bin_dir / "uv"
    uv.write_text(
        "#!/usr/bin/env python3\nimport json, sys\nfrom pathlib import Path\n"
        'Path("uv_args.json").write_text(json.dumps(sys.argv[1:]))\n'
    )
    uv.chmod(0o755)
    base_env = {
        "PATH": os.pathsep.join([str(bin_dir), str(Path(mise).parent), str(Path(sys.executable).parent), os.defpath]),
        "HOME": str(tmp_path),
        "MISE_CONFIG_DIR": str(tmp_path / "config"),
        "MISE_STATE_DIR": str(tmp_path / "mise-state"),
        "MISE_TRUSTED_CONFIG_PATHS": str(tmp_path),
    }
    assert run(tmp_path, base_env, "mise", "tasks", "validate").returncode == 0
    assert run(tmp_path, base_env, "mise", "run", "serve:docs").returncode == 0
    assert json.loads((tmp_path / "uv_args.json").read_text()) == [
        "run",
        "--locked",
        "zensical",
        "serve",
        "-a",
        "127.0.0.1:8000",
    ]
    assert run(tmp_path, base_env | {"PORT": "9123"}, "mise", "run", "serve:docs").returncode == 0
    assert json.loads((tmp_path / "uv_args.json").read_text()) == [
        "run",
        "--locked",
        "zensical",
        "serve",
        "-a",
        "127.0.0.1:9123",
    ]
