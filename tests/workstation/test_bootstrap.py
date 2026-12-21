from __future__ import annotations

import json
import os
import re
import shutil
import subprocess
import sys
import tomllib
from pathlib import Path
from typing import TypedDict, cast

import pytest
import yaml

from repo_helpers import ROOT, WORKFLOWS
from repo_helpers import toml_value as _toml_value

INSTALLER = ROOT / "install.sh"
# A hung bootstrap must fail its own test instead of consuming the CI job limit.
TIMEOUT_SECONDS = 60


class ToolCall(TypedDict):
    tool: str
    args: list[str]
    ignored_mise: str | None


FAKE_TOOL = """#!{python}
import json
import os
from pathlib import Path
import sys

tool = Path(sys.argv[0]).name
args = sys.argv[1:]
with Path(os.environ["BOOTSTRAP_LOG"]).open("a", encoding="utf-8") as stream:
    stream.write(json.dumps({{"tool": tool, "args": args, "ignored_mise": os.environ.get("MISE_IGNORED_CONFIG_PATHS")}}) + "\\n")

if tool == "git" and args[:2] == ["clone", "https://github.com/fmind/dot.git"]:
    Path(args[2]).mkdir(parents=True)
elif tool == "mise" and "which" in args and args[-1] == "chezmoi":
    print(os.environ["FAKE_CHEZMOI_BIN"])
elif tool == "curl" and "FAKE_MISE_STOCK" in os.environ:
    import io, tarfile
    dest = args[args.index("-o") + 1]
    url = args[-1]
    Path(f"{{os.environ['BOOTSTRAP_LOG']}}.requested").write_text(url, encoding="utf-8")
    if os.environ.get("FAKE_MISE_TRUNCATED"):
        Path(dest).write_bytes(b"partial-tar")
        raise SystemExit(18)
    buf = io.BytesIO()
    stock_path = Path(os.environ["FAKE_MISE_STOCK"])
    payload = b"tampered" if os.environ.get("FAKE_MISE_TAMPERED") else stock_path.read_bytes()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        info = tarfile.TarInfo("mise/bin/mise")
        info.size = len(payload)
        info.mode = 0o755
        tf.addfile(info, io.BytesIO(payload))
    Path(dest).write_bytes(buf.getvalue())
elif tool == "curl":
    raise SystemExit(99)
"""


def pinned_mise_version() -> str:
    match = re.search(r'^MINIMUM_MISE_VERSION="([0-9.]+)"$', INSTALLER.read_text(encoding="utf-8"), re.MULTILINE)
    assert match is not None
    return match.group(1)


class BootstrapFixture:
    def __init__(self, root: Path, *, mise_installed: bool = True, chezmoi_installed: bool = True) -> None:
        self.home = root / "home"
        self.bin = root / "bin"
        self.log = root / "calls.jsonl"
        self.source = self.home / ".local" / "share" / "chezmoi"
        self.bin.mkdir(parents=True)
        stock = root / "stock"
        stock.mkdir()
        for name in ("chezmoi", "curl", "git", "mise"):
            in_bin = (mise_installed or name != "mise") and (chezmoi_installed or name != "chezmoi")
            executable = (self.bin if in_bin else stock) / name
            executable.write_text(FAKE_TOOL.format(python=sys.executable), encoding="utf-8")
            executable.chmod(0o755)
        self.environment = {
            "BOOTSTRAP_LOG": str(self.log),
            "HOME": str(self.home),
            "LANG": "C.UTF-8",
            "PATH": f"{self.bin}{os.pathsep}/usr/bin{os.pathsep}/bin",
            "SKIP_GIT_PULL": "true",
        }
        if not mise_installed:
            self.environment["FAKE_MISE_STOCK"] = str(stock / "mise")
        if not chezmoi_installed:
            self.environment["FAKE_CHEZMOI_BIN"] = str(stock / "chezmoi")

    def run(self, *, script: Path = INSTALLER) -> subprocess.CompletedProcess[str]:
        bash = shutil.which("bash")
        if bash is None:
            raise AssertionError("bash must be installed")
        return subprocess.run(
            [bash, str(script)],
            env=self.environment,
            check=False,
            capture_output=True,
            text=True,
            timeout=TIMEOUT_SECONDS,
        )

    def calls(self) -> list[ToolCall]:
        if not self.log.exists():
            return []
        return [cast(ToolCall, json.loads(line)) for line in self.log.read_text(encoding="utf-8").splitlines()]


def test_first_install_and_rerun_use_the_bounded_task_sequence(tmp_path: Path) -> None:
    fixture = BootstrapFixture(tmp_path)
    first = fixture.run()
    second = fixture.run()

    assert first.returncode == 0, first.stdout + first.stderr
    assert second.returncode == 0, second.stdout + second.stderr
    source = str(fixture.source)
    expected = [
        {"tool": "git", "args": ["clone", "https://github.com/fmind/dot.git", source]},
        {"tool": "mise", "args": ["trust", "-y", f"{source}/mise.toml"]},
        {"tool": "chezmoi", "args": ["init", "--force", "--source", source]},
        {"tool": "mise", "args": ["-C", source, "run", "install"]},
        {"tool": "mise", "args": ["trust", "-y", f"{source}/mise.toml"]},
        {"tool": "chezmoi", "args": ["init", "--force", "--source", source]},
        {"tool": "mise", "args": ["-C", source, "run", "install"]},
    ]
    assert [(c["tool"], c["args"]) for c in fixture.calls()] == [(c["tool"], c["args"]) for c in expected]
    assert not (fixture.home / ".config" / "chezmoi" / "key.txt").exists()

    # Rerun with SKIP_GIT_PULL unset fast-forwards the existing repository.
    fixture.environment.pop("SKIP_GIT_PULL", None)
    fixture.log.unlink()
    third = fixture.run()
    assert third.returncode == 0, third.stdout + third.stderr
    assert [(c["tool"], c["args"]) for c in fixture.calls()] == [
        ("git", ["-C", source, "pull", "--ff-only"]),
        ("mise", ["trust", "-y", f"{source}/mise.toml"]),
        ("chezmoi", ["init", "--force", "--source", source]),
        ("mise", ["-C", source, "run", "install"]),
    ]


def test_missing_chezmoi_uses_locked_repository_install(tmp_path: Path) -> None:
    fixture = BootstrapFixture(tmp_path, chezmoi_installed=False)
    result = fixture.run()

    assert result.returncode == 0, result.stdout + result.stderr
    source = str(fixture.source)
    ignored = str(fixture.home / ".config" / "mise")
    assert fixture.calls() == [
        {"tool": "git", "args": ["clone", "https://github.com/fmind/dot.git", source], "ignored_mise": None},
        {"tool": "mise", "args": ["trust", "-y", f"{source}/mise.toml"], "ignored_mise": None},
        {
            "tool": "mise",
            "args": ["-C", source, "--locked", "install", "-y", "chezmoi"],
            "ignored_mise": ignored,
        },
        {"tool": "mise", "args": ["-C", source, "which", "chezmoi"], "ignored_mise": ignored},
        {"tool": "chezmoi", "args": ["init", "--force", "--source", source], "ignored_mise": None},
        {"tool": "mise", "args": ["-C", source, "run", "install"], "ignored_mise": None},
    ]


def test_missing_mise_is_installed_at_the_tested_version(tmp_path: Path) -> None:
    import hashlib
    import io
    import platform
    import tarfile

    fixture = BootstrapFixture(tmp_path, mise_installed=False)
    stock = Path(fixture.environment["FAKE_MISE_STOCK"])
    # Tampered archive against real install.sh fails checksum verification before extraction.
    fixture.environment["FAKE_MISE_TAMPERED"] = "1"
    bad = fixture.run()
    assert bad.returncode != 0
    assert "checksum mismatch" in bad.stderr
    assert not (fixture.home / ".local/bin/mise").exists()
    fixture.environment.pop("FAKE_MISE_TAMPERED")
    fixture.log.unlink()

    # Valid archive with matching pinned SHA-256 installs ~/.local/bin/mise atomically.
    buf = io.BytesIO()
    payload = stock.read_bytes()
    with tarfile.open(fileobj=buf, mode="w:gz") as tf:
        info = tarfile.TarInfo("mise/bin/mise")
        info.size = len(payload)
        info.mode = 0o755
        tf.addfile(info, io.BytesIO(payload))
    expected_sha = hashlib.sha256(buf.getvalue()).hexdigest()
    # Patch only the current platform's SHA in a temp copy so real sha256sum verifies the tarball.
    machine = platform.machine().lower()
    plat = (
        "macos-arm64"
        if sys.platform == "darwin"
        else ("linux-arm64" if machine in {"aarch64", "arm64"} else "linux-x64")
    )
    patched = tmp_path / "install.sh"
    text = INSTALLER.read_text(encoding="utf-8")
    patched.write_text(
        re.sub(rf'(mise_platform="{plat}"\s+mise_sha256=")[0-9a-f]{{64}}"', rf'\g<1>{expected_sha}"', text),
        encoding="utf-8",
    )
    # Use a deterministic tarball without gzip mtime variance.
    fixture.bin.joinpath("curl").write_text(
        f"#!{sys.executable}\n"
        "import os, sys\nfrom pathlib import Path\n"
        'args = sys.argv[1:]\nPath(os.environ["BOOTSTRAP_LOG"] + ".requested").write_text(args[-1])\n'
        f'Path(args[args.index("-o") + 1]).write_bytes({buf.getvalue()!r})\n',
        encoding="utf-8",
    )
    fixture.bin.joinpath("curl").chmod(0o755)
    result = fixture.run(script=patched)

    assert result.returncode == 0, result.stdout + result.stderr
    requested = Path(f"{fixture.log}.requested").read_text(encoding="utf-8")
    assert f"v{pinned_mise_version()}/mise-v{pinned_mise_version()}-{plat}.tar.gz" in requested
    assert (fixture.home / ".local/bin/mise").is_file()


def test_interrupted_mise_download_is_never_executed(tmp_path: Path) -> None:
    fixture = BootstrapFixture(tmp_path, mise_installed=False)
    fixture.environment["FAKE_MISE_TRUNCATED"] = "1"
    result = fixture.run()

    assert result.returncode == 18, result.stdout + result.stderr
    assert not (fixture.home / ".local/bin/mise").exists()
    assert not fixture.source.exists()
    (download,) = fixture.calls()
    assert download["tool"] == "curl"
    assert not Path(download["args"][download["args"].index("-o") + 1]).exists()


def test_every_copy_of_the_mise_version_agrees() -> None:
    copies = {"install.sh": pinned_mise_version()}
    setup_mise_workflows: set[str] = set()
    # Check shipped templates (jdx/mise-action) and any explicit version inputs on setup-mise against install.sh and mise.toml.
    for path in WORKFLOWS:
        workflow = yaml.safe_load(path.read_text(encoding="utf-8"))
        relative = path.relative_to(ROOT).as_posix()
        for name, job in workflow["jobs"].items():
            for index, step in enumerate(job.get("steps", [])):
                uses = step.get("uses", "")
                if uses.startswith("jdx/mise-action@"):
                    copies[f"{relative}:{name}:{index}"] = str(step.get("with", {}).get("version"))
                elif uses.startswith("fmind/.github/actions/setup-mise@"):
                    setup_mise_workflows.add(relative)
                    if "version" in (step.get("with") or {}):
                        copies[f"{relative}:{name}:{index}"] = str(step["with"]["version"])
    core = tomllib.loads((ROOT / "skills/mise/templates/repo-core.toml").read_text(encoding="utf-8"))
    for template_file in (
        "skills/mise/templates/repo-core.toml",
        "skills/python/references/foundation/templates/mise.toml",
        "skills/go/references/foundation/templates/mise.toml",
        "skills/infra/references/opentofu/templates/mise.toml",
        "skills/docs/references/site/templates/mise.toml",
    ):
        config = tomllib.loads((ROOT / template_file).read_text(encoding="utf-8"))
        copies[template_file] = str(config.get("min_version"))
        assert config.get("settings") == core["settings"], template_file
        assert core["tools"].keys() <= config.get("tools", {}).keys(), template_file
    copies["mise.toml"] = str(tomllib.loads((ROOT / "mise.toml").read_text(encoding="utf-8")).get("min_version"))
    readme_match = re.search(r"requires mise (\d{4}\.\d+\.\d+)", (ROOT / "README.md").read_text(encoding="utf-8"))
    assert readme_match is not None, "README.md missing mise version pin"
    copies["README.md"] = readme_match.group(1)

    for repo_wf in (".github/workflows/ci.yml", ".github/workflows/security.yml"):
        assert repo_wf in setup_mise_workflows, f"{repo_wf} not using setup-mise: {sorted(setup_mise_workflows)}"
    assert set(copies.values()) == {pinned_mise_version()}, copies


# Run the real mise task graph and chezmoi hooks in an empty home; stub installs,
# bat, uv tasks, lefthook, deploy, and vim to avoid network or host writes.
TASK_TOOL = r"""#!{python}
import os
from pathlib import Path
import sys

home = Path.home()
tool = Path(sys.argv[0]).name
args = sys.argv[1:]
def record(event):
    with Path(os.environ["TASK_LOG"]).open("a") as stream:
        stream.write(event + "\n")

if tool == "mise":
    if args[:1] == ["prune"]:
        record("prune")
        raise SystemExit(0)
    if args[:1] == ["reshim"]:
        record("reshim")
        raise SystemExit(0)
    if "install" in args and "--locked" in args:
        if "-C" in args:
            record("global-install")
            if os.environ.get("FAIL_STEP") == "global-install":
                raise SystemExit(42)
            for shim in ("bat", "supagents"):
                target = home / ".local/share/mise/shims" / shim
                target.parent.mkdir(parents=True, exist_ok=True)
                if not target.exists():
                    target.symlink_to(__file__)
        else:
            record("repository-install")
        raise SystemExit(0)
    os.execv(os.environ["REAL_MISE"], [os.environ["REAL_MISE"], *args])
elif tool == "chezmoi":
    record("seed" if "scripts" in args else "apply")
    os.execv(os.environ["REAL_CHEZMOI"], [os.environ["REAL_CHEZMOI"],
        "--source", os.environ["TASK_SOURCE"], "--destination", str(home),
        "--config", os.environ["TASK_CONFIG"],
        "--persistent-state", str(home / "chezmoi-state.boltdb"), *args])
elif tool == "bat":
    cache = home / ".cache/bat"
    if args == ["--cache-dir"]:
        print(cache)
    elif args == ["--version"]:
        print("bat fixture")
    elif args == ["cache", "--build"]:
        cache.mkdir(parents=True, exist_ok=True)
        record("theme-cache")
    else:
        raise SystemExit(43)
elif tool == "supagents":
    if args == ["--version"]:
        print(os.environ.get("SUPAGENTS_VERSION", "supagents 2.0.0"))
    elif args[:1] == ["build"]:
        for rel in (
            ".gemini/config/agents/fmind-review-code.md",
            ".copilot/agents/fmind-review-code.agent.md",
            ".pi/agent/agents/fmind-review-code.md",
        ):
            out = home / rel
            out.parent.mkdir(parents=True, exist_ok=True)
            out.write_text("---\nname: fmind-review-code\n---\n")
        record("supagents-build")
    elif args[:1] == ["clean"]:
        if "--no-input" not in args:
            raise SystemExit(44)
        record("supagents-clean")
    else:
        raise SystemExit(43)
elif tool == "go" and "./cmd/dot-tasks" in args and "completions" in args:
    record("completions")
elif tool == "dot":
    record("dot " + " ".join(args))
    os.execv(os.environ["DOT_BINARY"], ["dot", *args])
elif tool == "lefthook":
    record("hooks")
elif args == ["deploy"]:
    record("deploy")
    if os.environ.get("FAIL_STEP") == "deploy":
        raise SystemExit(42)
    dot = home / ".local/bin/dot"
    dot.parent.mkdir(parents=True, exist_ok=True)
    dot.unlink(missing_ok=True)
    dot.symlink_to(__file__)
else:
    record(" ".join(args))
"""


def run_task_bootstrap(
    root: Path, task: str, dot_binary: Path, *, old_dot: bool = False, fail_step: str = "", repeat: bool = False
) -> tuple[subprocess.CompletedProcess[str], Path, list[str]]:
    home = root / "home with spaces"
    source = home / "source"
    source.mkdir(parents=True)
    bin_directory = root / "bin"
    bin_directory.mkdir()
    tool = bin_directory / "fixture-tool"
    tool.write_text(TASK_TOOL.replace("{python}", sys.executable))
    tool.chmod(0o755)
    for name in ("mise", "chezmoi", "uv", "go", "lefthook"):
        (bin_directory / name).symlink_to(tool)
    config = tomllib.loads((ROOT / "mise.toml").read_text())
    # Keep task bodies, variables, and environment from the repository, but install no
    # real tools; the deploy fixture stands in for uv tool install.
    lines = ["[settings.task]", "run_auto_install = false"]
    for section in ("env", "vars"):
        lines.append(f"[{section}]")
        lines.extend(f"{key} = {json.dumps(value)}" for key, value in config[section].items())
    for name in ("full", "install", "apply", "completions"):
        lines.append(f"[tasks.{name}]")
        lines.extend(f"{key} = {_toml_value(value)}" for key, value in config["tasks"][name].items())
    for name in ("deploy", "vim"):
        lines.extend((f"[tasks.{name}]", f'run = "fixture-tool {name}"'))
    (source / "mise.toml").write_text("\n".join(lines))
    (source / ".chezmoiignore").write_text("configs\nmise.toml\n")
    (source / "configs").mkdir()
    (source / "configs/antigravity-settings.json").write_text(
        json.dumps({"target": "~/.gemini/antigravity-cli/settings.json", "managed": {"editorMode": "vim"}}) + "\n"
    )
    (source / "dot_agents/supagents").mkdir(parents=True)
    (source / "dot_agents/supagents/fmind-review-code.md").write_text("---\nname: fmind-review-code\n---\n")
    (source / "dot_config/mise").mkdir(parents=True)
    (source / "dot_config/mise/config.toml").write_text("[tools]\n")
    (source / "dot_config/bat/themes").mkdir(parents=True)
    (source / "dot_config/bat/themes/fmind.tmTheme").write_text("fixture theme\n")
    shutil.copyfile(ROOT / "run_after_dot-sync.sh", source / "run_after_dot-sync.sh")
    if old_dot:
        installed = home / ".local/bin/dot"
        installed.parent.mkdir(parents=True)
        installed.write_text('#!/bin/sh\necho "old dot has no trust command" >&2\nexit 99\n')
        installed.chmod(0o755)
    chezmoi_config = root / "chezmoi.toml"
    chezmoi_config.write_text("")
    real_mise, real_chezmoi = shutil.which("mise"), shutil.which("chezmoi")
    assert real_mise
    assert real_chezmoi
    log = root / "events"
    environment = {
        "HOME": str(home),
        "PATH": f"{bin_directory}{os.pathsep}/usr/bin{os.pathsep}/bin",
        "MISE_TRUSTED_CONFIG_PATHS": str(home),
        "MISE_DATA_DIR": str(root / "mise-data"),
        "REAL_MISE": real_mise,
        "REAL_CHEZMOI": real_chezmoi,
        "TASK_SOURCE": str(source),
        "TASK_CONFIG": str(chezmoi_config),
        "TASK_LOG": str(log),
        "DOT_BINARY": str(dot_binary),
        "FAIL_STEP": fail_step,
    }
    result = subprocess.run(
        [real_mise, "-C", str(source), "run", task],
        env=environment,
        capture_output=True,
        text=True,
        timeout=TIMEOUT_SECONDS,
        check=False,
    )
    if repeat:
        assert result.returncode == 0, result.stdout + result.stderr
        result = subprocess.run(
            [real_mise, "-C", str(source), "run", task],
            env=environment,
            capture_output=True,
            text=True,
            timeout=TIMEOUT_SECONDS,
            check=False,
        )
    return result, home, log.read_text().splitlines() if log.exists() else []


@pytest.mark.parametrize("task", ["full", "install"])
@pytest.mark.parametrize("old_dot", [False, True], ids=["fresh", "older-dot"])
def test_bootstrap_finishes_trust_and_theme_in_one_run(
    tmp_path: Path, dot_binary: Path, task: str, old_dot: bool
) -> None:
    result, home, events = run_task_bootstrap(tmp_path, task, dot_binary, old_dot=old_dot)

    assert result.returncode == 0, result.stdout + result.stderr
    assert events[:6] == [
        "repository-install",
        "seed",
        "global-install",
        "reshim",
        "deploy",
        "apply",
    ]
    assert events[6:12] == [
        f"dot sync --source {home / 'source'} --quiet",
        "theme-cache",
        "supagents-build",
        "supagents-clean",
        f"dot trust all {home / 'source'}",
        "completions",
    ]
    assert events[12:14] == ["prune", "reshim"]
    assert events[14:] == (["hooks", "vim"] if task == "install" else [])
    agy = json.loads((home / ".gemini/antigravity-cli/settings.json").read_text())
    assert agy["trustedWorkspaces"] == [str(home / "source")]
    assert (home / ".cache/bat/fmind-theme.stamp").is_file()
    assert (home / ".cache/fmind-dot/supagents.stamp").is_file()


@pytest.mark.parametrize("fail_step", ["global-install", "deploy"])
def test_bootstrap_failure_does_not_run_hooks_or_completions(tmp_path: Path, dot_binary: Path, fail_step: str) -> None:
    result, home, events = run_task_bootstrap(tmp_path, "full", dot_binary, old_dot=True, fail_step=fail_step)

    assert result.returncode != 0
    assert events[-1] == fail_step
    assert "apply" not in events
    assert not any(event.startswith("dot ") for event in events)
    assert not (home / ".cache/bat/fmind-theme.stamp").exists()
    assert not (home / ".cache/fmind-dot/supagents.stamp").exists()


def test_full_can_be_rerun_without_rebuilding_unchanged_theme(tmp_path: Path, dot_binary: Path) -> None:
    result, home, events = run_task_bootstrap(tmp_path, "full", dot_binary, repeat=True)

    assert result.returncode == 0, result.stdout + result.stderr
    assert events.count("theme-cache") == 1
    assert events.count("supagents-build") == 1
    assert events.count("supagents-clean") == 1
    assert events.count("completions") == 2
    agy = json.loads((home / ".gemini/antigravity-cli/settings.json").read_text())
    assert agy == {"editorMode": "vim", "trustedWorkspaces": [str(home / "source")]}


def test_supagents_hook_recovers_after_bare_apply_upgrade_and_deleted_output(tmp_path: Path, dot_binary: Path) -> None:
    home = tmp_path / "home with $dollar"
    source = home / "source"
    (source / "configs").mkdir(parents=True)
    (source / "dot_agents/supagents").mkdir(parents=True)
    (source / "dot_agents/supagents/fmind-review-code.md").write_text("---\nname: fmind-review-code\n---\n")
    log = tmp_path / "events"
    tool = tmp_path / "fixture-tool"
    tool.write_text(TASK_TOOL.replace("{python}", sys.executable))
    tool.chmod(0o755)

    def _sync(version: str = "supagents 2.0.0") -> list[str]:
        log.write_text("")
        res = subprocess.run(
            [str(dot_binary), "sync", "--source", str(source), "--quiet"],
            env={
                "HOME": str(home),
                "CHEZMOI_SOURCE_DIR": str(source),
                "PATH": "/usr/bin:/bin",
                "TASK_LOG": str(log),
                "SUPAGENTS_VERSION": version,
            },
            capture_output=True,
            text=True,
            timeout=60,
            check=False,
        )
        assert res.returncode == 0, res.stdout + res.stderr
        return log.read_text().splitlines()

    # Bare sync before supagents exists succeeds without poisoning state.
    assert _sync() == []
    shim = home / ".local/share/mise/shims/supagents"
    shim.parent.mkdir(parents=True, exist_ok=True)
    shim.symlink_to(tool)
    assert _sync() == ["supagents-build", "supagents-clean"]
    # Unchanged sync short-circuits via stamp.
    assert _sync() == []
    # Deleted compiled output self-heals on next sync.
    (home / ".copilot/agents/fmind-review-code.agent.md").unlink()
    assert _sync() == ["supagents-build", "supagents-clean"]
    # Version upgrade invalidates stamp and recompiles.
    assert _sync("supagents 2.1.0") == ["supagents-build", "supagents-clean"]
    # Retired global fmind-review-* source files are pruned without touching user files.
    installed_dir = home / ".agents/supagents"
    installed_dir.mkdir(parents=True)
    stale = installed_dir / "fmind-review-retired.md"
    stale.write_text("---\nname: fmind-review-retired\n---\n")
    user_file = installed_dir / "custom-user-role.md"
    user_file.write_text("---\nname: custom-user-role\n---\n")
    assert _sync("supagents 2.1.0") == ["supagents-build", "supagents-clean"]
    assert not stale.exists()
    assert user_file.is_file()


def test_repository_install_can_repair_a_broken_global_tool_config(tmp_path: Path) -> None:
    mise = shutil.which("mise")
    assert mise is not None
    source = tmp_path / "repository"
    source.mkdir()
    global_config = tmp_path / "global"
    global_config.mkdir()
    runtime = tmp_path / "runtime"
    runtime.mkdir()
    (global_config / "config.toml").write_text(f'[tools]\n"pypi:fixture" = "path:{runtime}"\n')
    config = tomllib.loads((ROOT / "mise.toml").read_text())
    task = config["tasks"]["full"]["run"][0]
    # The real first bootstrap step must ignore a home tool that cannot satisfy
    # --locked. No repository tools are needed for this isolated selection probe.
    (source / "mise.toml").write_text(
        f"[vars]\nrepo_mise = {json.dumps(config['vars']['repo_mise'])}\n"
        f"[settings.task]\nrun_auto_install = false\n[tasks.probe]\nrun = {json.dumps(task)}\n"
    )
    result = subprocess.run(
        [mise, "-C", str(source), "run", "probe"],
        env={
            "HOME": str(tmp_path),
            "PATH": str(Path(mise).parent) + os.pathsep + os.defpath,
            "MISE_CONFIG_DIR": str(global_config),
            "MISE_TRUSTED_CONFIG_PATHS": str(source),
            "MISE_OFFLINE": "1",
        },
        capture_output=True,
        text=True,
        check=False,
        timeout=TIMEOUT_SECONDS,
    )
    assert result.returncode == 0, result.stdout + result.stderr
    assert not (tmp_path / ".local/share/mise/installs").exists()
