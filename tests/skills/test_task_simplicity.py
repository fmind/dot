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
from repo_helpers import toml_value as _toml_value

# These tests run repository hooks through mise shims, which resolve tools from the real HOME.
pytestmark = pytest.mark.real_home

STARTERS = {
    "python": "skills/python/references/foundation/templates/mise.toml",
    "go": "skills/go/references/foundation/templates/mise.toml",
    "terraform": "skills/infra/references/opentofu/templates/mise.toml",
    "docs": "skills/docs/references/site/templates/mise.toml",
}
# A hung task must fail its own test instead of consuming the CI job limit.
TIMEOUT_SECONDS = 120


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
    """Shim `uv run ... ruff ARGS` to the locked tests venv Ruff so hooks run without network."""
    bin_dir = root / "bin"
    bin_dir.mkdir()
    ruff = ROOT / "tests/.venv/bin/ruff"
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
    assert "mise tasks validate" in check_cmds
    assert "lefthook validate" in check_cmds
    assert "arbitre --strict-exit" in check_cmds
    assert "betterleaks config check --config .betterleaks.toml" in check_cmds
    assert any(cmd.startswith("betterleaks fs .") for cmd in check_cmds)
    assert list(config["tools"]) == sorted(config["tools"]), f"{starter}: [tools] must be sorted"
    assert list(config["tasks"]) == sorted(config["tasks"]), f"{starter}: [tasks] must be sorted"
    if starter == "docs":
        assert any(cmd.startswith("lychee ") for cmd in check_cmds)
        assert "typos" in check_cmds
        assert "python" in config["tools"]
    else:
        assert not any(cmd.startswith("lychee ") or cmd == "typos" for cmd in check_cmds)
    if starter == "go":
        assert config["env"]["GOTOOLCHAIN"] == "local"
        assert "golangci-lint config verify" in check_cmds
        assert "go mod tidy -diff" in check_cmds
        assert "go mod verify" in check_cmds
        assert "go mod download" in config["tasks"]["install"]["run"]
        assert "go mod tidy" not in config["tasks"]["install"]["run"]
        assert "-shuffle=on" in config["tasks"]["test"]["run"]
        assert "-trimpath" in config["tasks"]["build"]["run"]
        assert "@latest" not in config["tasks"]["vuln"]["run"]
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


def test_starter_toml_templates_parse_after_substitution() -> None:
    replacements = {
        "<owner>": "example",
        "<slug>": "starter-app",
        "<package>": "starter_app",
        "<description>": "Starter project",
        "<holder>": "Fixture Author",
        "<year>": "2026",
        "<python_major_minor>": "3.15",
        "<audience>": "engineers",
        "<achieve an outcome>": "ship cleanly",
        "<expected output>": "0.1.0",
    }
    for rel in (
        "skills/python/references/foundation/templates/pyproject.toml.template",
        "skills/docs/references/site/templates/zensical.toml",
    ):
        raw = (ROOT / rel).read_text(encoding="utf-8")
        for placeholder, value in replacements.items():
            raw = raw.replace(placeholder, value)
        parsed = tomllib.loads(raw)
        assert isinstance(parsed, dict), rel
        assert parsed, rel


@pytest.mark.parametrize("starter", STARTERS)
def test_secret_scan_covers_untracked_files(tmp_path: Path, starter: str) -> None:
    config = tomllib.loads((ROOT / STARTERS[starter]).read_text(encoding="utf-8"))
    leak_cmd = next(cmd for cmd in config["tasks"]["check"]["run"] if cmd.startswith("betterleaks fs ."))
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


def test_go_staged_formatter_preserves_unselected_files(tmp_path: Path) -> None:
    env = materialize(tmp_path, "go")
    gci = subprocess.check_output(["mise", "which", "golangci-lint"], cwd=ROOT, text=True, timeout=60).strip()
    env["PATH"] = f"{Path(gci).parent}:{env['PATH']}"
    (tmp_path / "go.mod").write_text("module example.com/fmttest\n\ngo 1.27\n", encoding="utf-8")
    (tmp_path / ".golangci.yml").write_text(
        (ROOT / "skills/go/references/foundation/templates/golangci.yml")
        .read_text(encoding="utf-8")
        .replace("<import_path>", "example.com/fmttest"),
        encoding="utf-8",
    )
    selected = tmp_path / "chosen space ' ; $(touch injected).go"
    unrelated = tmp_path / "unrelated.go"
    source = 'package fmttest\nimport "fmt"\nfunc F(a int, b int){fmt.Println(a,b)}\n'
    selected.write_text(source, encoding="utf-8")
    unrelated.write_text(source, encoding="utf-8")
    hooks = yaml.safe_load((ROOT / "skills/go/references/foundation/templates/lefthook.yml").read_text())["pre-commit"][
        "jobs"
    ]
    go_hook = next(hook for hook in hooks if hook.get("name") == "format Go")
    assert "{staged_files}" in go_hook["run"]
    assert go_hook["stage_fixed"] is True
    cmd = go_hook["run"].replace("{staged_files}", shlex.quote(selected.name))
    result = run(tmp_path, env, "sh", "-c", cmd)
    assert result.returncode == 0, result.stdout + result.stderr
    assert selected.read_text(encoding="utf-8") != source
    assert unrelated.read_text(encoding="utf-8") == source
    assert not (tmp_path / "injected").exists()


def test_go_golangci_template_verifies_and_allows_idiomatic_structs_and_err_shadowing(tmp_path: Path) -> None:
    env = materialize(tmp_path, "go")
    gci = subprocess.check_output(["mise", "which", "golangci-lint"], cwd=ROOT, text=True, timeout=60).strip()
    go_bin = subprocess.check_output(["mise", "which", "go"], cwd=ROOT, text=True, timeout=60).strip()
    env["PATH"] = f"{Path(gci).parent}:{Path(go_bin).parent}:{env['PATH']}"
    env["GOMODCACHE"] = (
        os.environ.get("GOMODCACHE")
        or subprocess.check_output([go_bin, "env", "GOMODCACHE"], text=True, timeout=30).strip()
    )
    env["GOCACHE"] = (
        os.environ.get("GOCACHE") or subprocess.check_output([go_bin, "env", "GOCACHE"], text=True, timeout=30).strip()
    )
    env["GOLANGCI_LINT_CACHE"] = str(tmp_path / "gci-cache")
    (tmp_path / "go.mod").write_text("module example.com/lintprobe\n\ngo 1.27\n", encoding="utf-8")
    (tmp_path / ".golangci.yml").write_text(
        (ROOT / "skills/go/references/foundation/templates/golangci.yml")
        .read_text(encoding="utf-8")
        .replace("<import_path>", "example.com/lintprobe"),
        encoding="utf-8",
    )
    (tmp_path / "probe.go").write_text(
        """// Package lintprobe exercises the Go linter template.
package lintprobe

import (
\t"context"
\t"errors"
\t"fmt"
\t"log/slog"
)

// Config holds probe settings.
type Config struct {
\tEnabled bool
\tPort    int64
\tDebug   bool
\tName    string
}

// Parse reads a numeric port into Config.
func Parse(ctx context.Context, logger *slog.Logger, s string) (Config, error) {
\tvar cfg Config
\tif s == "" {
\t\treturn cfg, errors.New("empty")
\t}
\terr := errors.New("outer")
\tif n, err := fmt.Sscanf(s, "%d", &cfg.Port); err != nil {
\t\tlogger.WarnContext(ctx, "parse failed", "count", n, "error", err)
\t\treturn cfg, fmt.Errorf("parse: %w", err)
\t}
\t_ = err
\tcfg.Name = s
\treturn cfg, nil
}
""",
        encoding="utf-8",
    )
    (tmp_path / "internal/priv").mkdir(parents=True)
    (tmp_path / "internal/priv/priv.go").write_text("package priv\n\nfunc Helper() {}\n", encoding="utf-8")
    verify = run(tmp_path, env, "golangci-lint", "config", "verify")
    assert verify.returncode == 0, verify.stdout + verify.stderr
    lint = run(tmp_path, env, "golangci-lint", "run", "./...")
    assert lint.returncode == 0, lint.stdout + lint.stderr

    # Confirm public exported doc comments are enforced outside internal/.
    undoc_file = tmp_path / "undoc.go"
    undoc_file.write_text("package lintprobe\n\nfunc Undoc() {}\n", encoding="utf-8")
    undoc_check = run(tmp_path, env, "golangci-lint", "run", "./...")
    undoc_file.unlink()
    assert undoc_check.returncode != 0, "expected revive to require doc comment on exported root symbol"
    assert "(revive)" in undoc_check.stdout + undoc_check.stderr, undoc_check.stdout + undoc_check.stderr

    # Confirm revive default rules are active (not silently cleared by rules overrides).
    bad_file = tmp_path / "bad.go"
    bad_file.write_text(
        'package lintprobe\n\n// Bad triggers indent-error-flow.\nfunc Bad(s string) int {\n\tbadName := 1\n\tif s == "" {\n\t\treturn badName\n\t} else {\n\t\treturn 2\n\t}\n}\n',
        encoding="utf-8",
    )
    revive_check = run(tmp_path, env, "golangci-lint", "run", "./...")
    bad_file.unlink()
    assert revive_check.returncode != 0, "expected revive to reject indent-error-flow"
    assert "(revive)" in revive_check.stdout + revive_check.stderr, revive_check.stdout + revive_check.stderr


@pytest.mark.parametrize(
    ("kind", "tool", "match_key", "match_val", "rel_dir", "sel_name", "unrel_name", "source", "cmd_needle"),
    [
        (
            "go",
            "golangci-lint",
            "name",
            "format Go",
            "dot",
            "selected space ' ; $(touch injected).go",
            "unrelated.go",
            "package p\n\nvar x=1+2\n",
            "golangci-lint fmt",
        ),
        (
            "python",
            None,
            "glob",
            "**/*.py",
            "",
            "chosen space ' ; $(touch injected).py",
            "unrelated.py",
            "import os\nx=1\n",
            "ruff format",
        ),
        (
            "lua",
            "stylua",
            "glob",
            "**/*.lua",
            "dot_config/nvim",
            "selected space.lua",
            "unrelated.lua",
            "local x={1,2,3}\n",
            "stylua ",
        ),
        (
            "typst",
            "typstyle",
            "glob",
            "{dot_agents,skills}/**/*.typ",
            "dot_agents",
            "selected space ' ; $(touch injected).typ",
            "unrelated.typ",
            "#let  x=1+2\n",
            None,
        ),
        (
            "shell",
            "shfmt",
            "name",
            "format shell scripts",
            "",
            "run_selected space ' ; $(touch injected).sh",
            "run_unrelated.sh",
            "#!/bin/sh\nprintf   '%s\\n'   hello\n",
            "shfmt ",
        ),
    ],
    ids=["go", "python", "lua", "typst", "shell"],
)
def test_repository_lefthook_formatters_preserve_unselected_files(
    tmp_path: Path,
    kind: str,
    tool: str | None,
    match_key: str,
    match_val: str,
    rel_dir: str,
    sel_name: str,
    unrel_name: str,
    source: str,
    cmd_needle: str | None,
) -> None:
    mise_cfg = tomllib.loads((ROOT / "mise.toml").read_text())
    env = materialize(tmp_path, "mise.toml", prefix="format")
    if tool is None:
        _route_uv_to_ruff(tmp_path, env)
    else:
        tool_bin = subprocess.check_output(["mise", "which", tool], cwd=ROOT, text=True, timeout=60).strip()
        env["PATH"] = f"{Path(tool_bin).parent}:{env['PATH']}"
    target_dir = tmp_path / rel_dir if rel_dir else tmp_path
    target_dir.mkdir(parents=True, exist_ok=True)
    if kind == "go":
        shutil.copy2(ROOT / "dot/.golangci.yml", target_dir / ".golangci.yml")
        (target_dir / "go.mod").write_text("module example.com/fixture\n\ngo 1.27\n", encoding="utf-8")
        env["GOTOOLCHAIN"] = "local"
        go_bin = subprocess.check_output(["mise", "which", "go"], cwd=ROOT, text=True, timeout=60).strip()
        env["GOCACHE"] = (
            os.environ.get("GOCACHE")
            or subprocess.check_output([go_bin, "env", "GOCACHE"], text=True, timeout=30).strip()
        )
        env["GOLANGCI_LINT_CACHE"] = str(tmp_path / "gci-cache")
    selected, unrelated = target_dir / sel_name, target_dir / unrel_name
    selected.write_text(source)
    unrelated.write_text(source)

    hooks = yaml.safe_load((ROOT / "lefthook.yml").read_text())["pre-commit"]["jobs"]
    matched = [h for h in hooks if match_val in str(h.get(match_key, ""))]
    assert matched
    for hook in matched:
        assert hook["run"].endswith(" -- {staged_files}")
        assert hook["stage_fixed"] is True
        if kind == "typst":
            assert "fmind.typ" in hook.get("exclude", "")
        if kind == "shell":
            shell_scripts = mise_cfg["vars"]["shell_scripts"].split()
            assert hook["glob"] == "{" + ",".join(shell_scripts) + "}"
        staged_arg = str(selected.relative_to(tmp_path))
        result = run(tmp_path, env, "sh", "-c", hook["run"].replace("{staged_files}", shlex.quote(staged_arg)))
        assert result.returncode == 0, result.stderr
    assert selected.read_text() != source
    assert unrelated.read_text() == source
    assert not (tmp_path / "injected").exists()
    if cmd_needle is not None:
        if kind == "shell":
            (tmp_path / "install.sh").write_text(source)
            (tmp_path / "dot_local/bin").mkdir(parents=True)
            (tmp_path / "dot_local/bin/executable_nvim-tty").write_text(source)
            (tmp_path / "dot_local/libexec/systemd").mkdir(parents=True)
            (tmp_path / "dot_local/libexec/systemd/executable_fixture").write_text(source)
        fmt_cmds = [cmd for cmd in mise_cfg["tasks"]["format"]["run"] if isinstance(cmd, str) and cmd_needle in cmd]
        assert fmt_cmds
        for raw_cmd in fmt_cmds:
            expanded = raw_cmd.replace("{{vars.shell_scripts}}", mise_cfg["vars"]["shell_scripts"])
            assert run(tmp_path, env, "sh", "-c", expanded).returncode == 0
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
    assert json.loads((tmp_path / "tofu_args.json").read_text()) == ["fmt", "--", selected]
    assert run(tmp_path, env, "mise", "run", "format").returncode == 0
    assert json.loads((tmp_path / "tofu_args.json").read_text()) == ["fmt", "-recursive"]
    assert json.loads((tmp_path / "dprint_args.json").read_text()) == ["fmt", "--allow-no-files"]
    env["TOFU_EXIT"] = "1"
    assert run(tmp_path, env, "sh", "-c", cmd).returncode != 0


@pytest.mark.parametrize("starter_path", [STARTERS["docs"]])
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


def test_staged_betterleaks_hook_catches_secret_and_passes_clean_diff(tmp_path: Path) -> None:
    jobs = yaml.safe_load((ROOT / "lefthook.yml").read_text(encoding="utf-8"))["pre-commit"]["jobs"]
    safety = next(j for j in jobs if j.get("name") == "safety checks")
    leak_job = next(j for j in safety["group"]["jobs"] if j.get("name") == "check leaks (staged)")
    cmd_template = leak_job["run"]

    def _run_hook(repo: Path, env: dict[str, str]) -> subprocess.CompletedProcess[str]:
        staged = subprocess.check_output(
            ["git", "-C", str(repo), "diff", "--cached", "--name-only", "--diff-filter=ACMR"],
            env=env,
            text=True,
            timeout=15,
        ).splitlines()
        cmd = cmd_template.replace("{staged_files}", " ".join(staged))
        return subprocess.run(
            ["sh", "-c", cmd], cwd=repo, env=env, capture_output=True, text=True, check=False, timeout=30
        )

    repo = tmp_path / "repo"
    repo.mkdir()
    git_env = {
        **os.environ,
        "GIT_AUTHOR_NAME": "Test",
        "GIT_AUTHOR_EMAIL": "test@example.com",
        "GIT_COMMITTER_NAME": "Test",
        "GIT_COMMITTER_EMAIL": "test@example.com",
        "GIT_CONFIG_GLOBAL": os.devnull,
        "GIT_CONFIG_NOSYSTEM": "1",
    }
    subprocess.run(["git", "init", "-q", str(repo)], env=git_env, check=True, timeout=15)
    (repo / "clean.txt").write_text("hello world\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "clean.txt"], env=git_env, check=True, timeout=15)
    clean_res = _run_hook(repo, git_env)
    assert clean_res.returncode == 0, clean_res.stdout + clean_res.stderr

    # Split prefix so repository secret scan never flags this test fixture.
    fake_tok = "ghp_" + "A1b2C3d4E5f6G7h8I9j0K1l2M3n4O5p6Q7r8"
    (repo / "leak.txt").write_text(f"TOKEN={fake_tok}\n", encoding="utf-8")
    subprocess.run(["git", "-C", str(repo), "add", "leak.txt"], env=git_env, check=True, timeout=15)
    leak_res = _run_hook(repo, git_env)
    assert leak_res.returncode != 0
    assert fake_tok not in (leak_res.stdout + leak_res.stderr)
