"""Exercise generated task scopes and shell-free argument forwarding."""

import json
import os
import re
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

REPO_CORE = ROOT / "skills/mise/templates/repo-core.toml"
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
    core = tomllib.loads(REPO_CORE.read_text(encoding="utf-8"))
    starter_path = ROOT / STARTERS[starter]
    config = tomllib.loads(starter_path.read_text(encoding="utf-8"))
    assert config["min_version"] == core["min_version"]
    assert config["settings"] == core["settings"]
    assert config["task_config"] == core["task_config"]
    for tool_name, tool_ver in core["tools"].items():
        assert config["tools"].get(tool_name) == tool_ver, f"{starter} drifted on core tool {tool_name}"
    for task_name, task_def in core["tasks"].items():
        assert config["tasks"].get(task_name) == task_def, f"{starter} drifted on core task {task_name}"
    # OpenSpec is opt-in, never wired into default starters.
    assert "github:Fission-AI/OpenSpec" not in config["tools"]
    assert "OPENSPEC_TELEMETRY" not in config.get("env", {})
    assert "check:specs" not in config["tasks"]
    assert "check:specs" not in config["tasks"]["check:local"]["depends"]
    if starter == "docs":
        assert {"check:links", "check:typos"} <= set(config["tasks"]["check:local"]["depends"])
        assert config["tasks"]["check:network"]["depends"] == ["check:vuln"]
        assert "python" in config["tools"]
    else:
        assert not ({"check:links", "check:typos"} & set(config["tasks"]["check:local"]["depends"]))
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


def test_security_policy_template_placeholders() -> None:
    security_text = (ROOT / "skills/github/templates/SECURITY.md").read_text(encoding="utf-8")
    assert "<owner>" in security_text
    assert "<slug>" in security_text
    rendered_security = security_text.replace("<owner>", "example").replace("<slug>", "demo-repo")
    assert re.findall(r"<[a-z][a-z0-9_-]*>", rendered_security) == []
    assert "https://github.com/example/demo-repo/releases/latest" in rendered_security
    assert "https://github.com/example/demo-repo/security/advisories/new" in rendered_security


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
    env = materialize(tmp_path, starter)
    betterleaks = subprocess.check_output(["mise", "which", "betterleaks"], cwd=ROOT, text=True, timeout=60).strip()
    env["PATH"] = f"{Path(betterleaks).parent}{os.pathsep}{env['PATH']}"
    env.update({"GIT_CONFIG_NOSYSTEM": "1", "GIT_CONFIG_GLOBAL": os.devnull})
    assert run(tmp_path, env, "git", "init", "-q").returncode == 0
    (tmp_path / ".betterleaks.toml").write_text(
        '[[rules]]\nid = "fixture"\ndescription = "Synthetic fixture"\nregex = "fixture-credential-[0-9]+"\n'
    )
    assert run(tmp_path, env, "mise", "run", "check:leaks").returncode == 0
    secret = tmp_path / "untracked.txt"
    secret.write_text("fixture-credential-12345\n")
    untracked = run(tmp_path, env, "mise", "run", "check:leaks")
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
    formatters = [hook for hook in hooks if "**/*.py" in hook.get("glob", "")]
    assert formatters
    for hook in formatters:
        task = hook["run"].split()[2]
        result = run(tmp_path, env, "mise", "run", task, selected.name)
        assert result.returncode == 0, result.stderr
    assert selected.read_text() == "import os\nimport sys\n\nx = 1\n"
    assert unrelated.read_text() == text
    assert not (tmp_path / "injected").exists()
    selected.write_text("invalid (\n")
    assert run(tmp_path, env, "mise", "run", "format:python").returncode != 0


def test_repository_python_hooks_format_only_staged_files(tmp_path: Path) -> None:
    env = materialize(tmp_path, "mise.toml", prefix="format:python")
    _route_uv_to_ruff(tmp_path, env)
    selected = tmp_path / "chosen space ' ; $(touch injected).py"
    unrelated = tmp_path / "unrelated.py"
    text = "import os\nx=1\n"
    selected.write_text(text)
    unrelated.write_text(text)
    hooks = yaml.safe_load((ROOT / "lefthook.yml").read_text())["pre-commit"]["jobs"]
    formatters = [hook for hook in hooks if "**/*.py" in hook.get("glob", "")]
    assert formatters
    for hook in formatters:
        assert hook["run"].endswith(" {staged_files}")
        assert hook["stage_fixed"] is True
        result = run(tmp_path, env, "mise", "run", hook["run"].split()[2], selected.name)
        assert result.returncode == 0, result.stderr
    # Ruff's defaults apply in the fixture: the safe fix drops the unused import, then formatting reflows.
    assert selected.read_text() == "x = 1\n"
    assert unrelated.read_text() == text
    assert not (tmp_path / "injected").exists()
    (tmp_path / "dot_local/bin").mkdir(parents=True)
    script = tmp_path / "dot_local/bin/executable_decision"
    script.write_text(text)
    assert run(tmp_path, env, "mise", "run", "format:python").returncode == 0
    assert unrelated.read_text() == "x = 1\n"
    assert script.read_text() == "x = 1\n"


def test_repository_lua_hook_preserves_unselected_files(tmp_path: Path) -> None:
    env = materialize(tmp_path, "mise.toml", prefix="format:lua")
    stylua = subprocess.check_output(["mise", "which", "stylua"], cwd=ROOT, text=True, timeout=60).strip()
    env["PATH"] = f"{Path(stylua).parent}:{env['PATH']}"
    directory = tmp_path / "dot_config/nvim"
    directory.mkdir(parents=True)
    selected, unrelated = directory / "selected space.lua", directory / "unrelated.lua"
    source = "local x={1,2,3}\n"
    selected.write_text(source)
    unrelated.write_text(source)
    hooks = yaml.safe_load((ROOT / "lefthook.yml").read_text())["pre-commit"]["jobs"]
    [hook] = [hook for hook in hooks if hook.get("glob") == "**/*.lua"]
    result = run(tmp_path, env, "mise", "run", hook["run"].split()[2], str(selected))
    assert result.returncode == 0, result.stderr
    assert selected.read_text() != source
    assert unrelated.read_text() == source
    assert run(tmp_path, env, "mise", "run", "format:lua").returncode == 0
    assert unrelated.read_text() != source


def test_repository_typst_hook_preserves_unselected_files(tmp_path: Path) -> None:
    env = materialize(tmp_path, "mise.toml", prefix="format:typst")
    typstyle = subprocess.check_output(["mise", "which", "typstyle"], cwd=ROOT, text=True, timeout=60).strip()
    env["PATH"] = f"{Path(typstyle).parent}:{env['PATH']}"
    selected = tmp_path / "selected space ' ; $(touch injected).typ"
    unrelated = tmp_path / "unrelated.typ"
    source = "#let  x=1+2\n"
    selected.write_text(source)
    unrelated.write_text(source)
    hooks = yaml.safe_load((ROOT / "lefthook.yml").read_text())["pre-commit"]["jobs"]
    [hook] = [hook for hook in hooks if hook.get("glob") == "**/*.typ"]
    assert hook["run"].endswith(" {staged_files}")
    assert hook["stage_fixed"] is True
    assert "fmind.typ" in hook.get("exclude", "")
    result = run(tmp_path, env, "mise", "run", hook["run"].split()[2], selected.name)
    assert result.returncode == 0, result.stderr
    assert selected.read_text() != source
    assert unrelated.read_text() == source
    assert not (tmp_path / "injected").exists()


def test_repository_shell_hook_preserves_unselected_files(tmp_path: Path) -> None:
    env = materialize(tmp_path, "mise.toml", prefix="format:shell")
    shfmt = subprocess.check_output(["mise", "which", "shfmt"], cwd=ROOT, text=True, timeout=60).strip()
    env["PATH"] = f"{Path(shfmt).parent}:{env['PATH']}"
    selected = tmp_path / "run_selected space ' ; $(touch injected).sh"
    unrelated = tmp_path / "run_unrelated.sh"
    source = "#!/bin/sh\nprintf   '%s\\n'   hello\n"
    selected.write_text(source)
    unrelated.write_text(source)
    hooks = yaml.safe_load((ROOT / "lefthook.yml").read_text())["pre-commit"]["jobs"]
    [hook] = [hook for hook in hooks if hook.get("run", "").startswith("mise run format:shell ")]
    assert hook["run"].endswith(" {staged_files}")
    assert hook["stage_fixed"] is True
    result = run(tmp_path, env, "mise", "run", hook["run"].split()[2], selected.name)
    assert result.returncode == 0, result.stderr
    assert selected.read_text() != source
    assert unrelated.read_text() == source
    assert not (tmp_path / "injected").exists()
    (tmp_path / "install.sh").write_text(source)
    (tmp_path / "dot_local/bin").mkdir(parents=True)
    (tmp_path / "dot_local/bin/executable_nvim-tty").write_text(source)
    assert run(tmp_path, env, "mise", "run", "format:shell").returncode == 0
    assert unrelated.read_text() != source


def test_terraform_formatter_forwards_files_and_failures(tmp_path: Path) -> None:
    env = materialize(tmp_path, "terraform")
    bin_dir = tmp_path / "bin"
    bin_dir.mkdir()
    tofu = bin_dir / "tofu"
    tofu.write_text(
        "#!/usr/bin/env python3\nimport json, os, sys\nfrom pathlib import Path\n"
        'Path("args.json").write_text(json.dumps(sys.argv[1:]))\n'
        'sys.exit(int(os.environ.get("TOFU_EXIT", "0")))\n'
    )
    tofu.chmod(0o755)
    env["PATH"] = f"{bin_dir}:{env['PATH']}"
    selected = "selected space.tf"
    assert run(tmp_path, env, "mise", "run", "format:tofu", selected).returncode == 0
    assert json.loads((tmp_path / "args.json").read_text()) == ["fmt", "-recursive", selected]
    assert run(tmp_path, env, "mise", "run", "format:tofu").returncode == 0
    assert json.loads((tmp_path / "args.json").read_text()) == ["fmt", "-recursive"]
    env["TOFU_EXIT"] = "1"
    assert run(tmp_path, env, "mise", "run", "format:tofu", selected).returncode != 0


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
