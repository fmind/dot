from __future__ import annotations

import hashlib
import json
import os
import subprocess
import sys
from pathlib import Path

import pytest

from dot_tasks import mise_refresh
from dot_tasks.mise_locks import bundle
from fmind_dot import process as process_module

CONFIG = """[settings]
lockfile_platforms = ["linux-x64", "macos-arm64"]
[tools]
"pypi:example" = "latest"
native = "latest"
linux_only = {version = "latest", os = ["linux"]}
"""


def write_bundle(directory: Path, content: bytes = b"old graph\n") -> None:
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "config.toml").write_text(CONFIG)
    graph = directory / "locks/example/1.0"
    graph.mkdir(parents=True, exist_ok=True)
    (graph / "uv.lock").write_bytes(content)
    (graph / "pyproject.toml").write_text("[project]\nname='example'\n")
    (directory / "mise.lock").write_text(
        'lockfile_version = 4\n[[tools."pypi:example"]]\nversion = "1.0"\n'
        f'uv = {{path = "locks/example/1.0", digest = "sha256:{hashlib.sha256(content).hexdigest()}"}}\n'
        '[[tools.native]]\nversion = "2.0"\n'
        '[tools.native."platforms.linux-x64"]\nurl = "https://example.org/linux"\nchecksum = "sha256:linux"\n'
        '[tools.native."platforms.macos-arm64"]\nurl = "https://example.org/macos"\nchecksum = "sha256:macos"\n'
        '[[tools.linux_only]]\nversion = "1.0"\n'
        '[tools.linux_only."platforms.linux-x64"]\nurl = "https://example.org/linux-only"\nchecksum = "sha256:linux-only"\n'
    )


def test_refresh_isolates_real_mise_config_and_handles_damaged_inputs(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    root = tmp_path / "repository"
    source = root / "dot_config/mise"
    live_config = tmp_path / "live/config.toml"
    live_config.parent.mkdir()
    live_config.write_text('"pypi:example"="path:/private/runtime"\n')
    system_config = tmp_path / "system/config.toml"
    system_config.parent.mkdir()
    system_config.write_text('[tools]\n"pypi:machine-only"="1.0"\n')
    monkeypatch.setenv("MISE_GLOBAL_CONFIG_FILE", str(live_config))
    monkeypatch.setenv("MISE_CONFIG_DIR", str(live_config.parent))
    monkeypatch.setenv("MISE_SYSTEM_CONFIG_FILE", str(system_config))
    monkeypatch.setenv("MISE_SYSTEM_CONFIG_DIR", str(system_config.parent))
    monkeypatch.setenv("MISE_MINIMUM_RELEASE_AGE", "0")
    monkeypatch.setenv("MISE_LOCKFILE_PLATFORMS", "linux-arm64")
    monkeypatch.setenv("MISE_IGNORED_CONFIG_PATHS", str(tmp_path))

    real_run = subprocess.run
    checked_mise_config = False
    commands: list[list[str]] = []
    staging: list[Path] = []

    def run(args: list[str], *, env: dict[str, str], timeout: float, cwd: Path) -> None:
        nonlocal checked_mise_config
        assert timeout > 0
        assert cwd != root
        commands.append(args)
        staging.append(cwd)
        cfg = Path(env["MISE_CONFIG_DIR"])
        assert cfg == cwd / ".config/mise"
        assert env["MISE_LOCKED"] == "0"
        assert "MISE_MINIMUM_RELEASE_AGE" not in env
        assert "MISE_LOCKFILE_PLATFORMS" not in env
        assert "MISE_IGNORED_CONFIG_PATHS" not in env
        if "--check" in args:
            return
        if not checked_mise_config:
            discovered = real_run(
                ["mise", "config", "ls", "--json"],
                cwd=cwd,
                env=env,
                check=True,
                capture_output=True,
                text=True,
                timeout=30,
            )
            assert [Path(e["path"]).resolve() for e in json.loads(discovered.stdout)] == [
                (cfg / "config.toml").resolve()
            ]
            checked_mise_config = True
        write_bundle(cfg, b"refreshed graph\n")

    monkeypatch.setattr(mise_refresh, "run_lock", run)
    for old_damage in ("none", "missing", "digest"):
        write_bundle(source)
        graph = source / "locks/example/1.0/uv.lock"
        if old_damage == "missing":
            graph.unlink()
        elif old_damage == "digest":
            graph.write_bytes(b"damaged graph\n")
        commands.clear()
        staging.clear()
        mise_refresh.refresh(root)
        assert commands == [["mise", "lock", "--global", "--yes"], ["mise", "lock", "--global", "--check"]]
        assert graph.read_bytes() == b"refreshed graph\n"
        assert live_config.read_text() == '"pypi:example"="path:/private/runtime"\n'
        assert all(not p.exists() for p in staging)
        bundle(source / "mise.lock")


@pytest.mark.parametrize(
    ("bump", "tools", "expected"),
    [
        (False, (), []),
        (True, (), ["--bump"]),
        (False, ("pypi:example",), ["--bump", "pypi:example"]),
        (False, ("pypi:example", "native"), ["--bump", "pypi:example", "native"]),
    ],
)
def test_refresh_passes_bump_and_tool_flags(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    bump: bool,
    tools: tuple[str, ...],
    expected: list[str],
) -> None:
    write_bundle(tmp_path / "dot_config/mise")
    commands: list[list[str]] = []

    def run(args: list[str], *, env: dict[str, str], timeout: float, cwd: Path) -> None:
        del timeout, cwd
        commands.append(args)
        if "--check" not in args:
            write_bundle(Path(env["MISE_CONFIG_DIR"]), b"refreshed\n")

    monkeypatch.setattr(mise_refresh, "run_lock", run)
    mise_refresh.refresh(tmp_path, bump=bump, tools=tools)
    assert commands == [["mise", "lock", "--global", "--yes", *expected], ["mise", "lock", "--global", "--check"]]


@pytest.mark.parametrize("failure", ["command", "check_failed", "missing_tool", "missing_graph", "digest"])
def test_refresh_failure_preserves_the_managed_bundle(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch, failure: str
) -> None:
    source = tmp_path / "dot_config/mise"
    write_bundle(source)
    before = bundle(source / "mise.lock")
    staging: list[Path] = []

    def run(args: list[str], *, env: dict[str, str], timeout: float, cwd: Path) -> None:
        assert timeout > 0
        staging.append(cwd)
        if "--check" in args:
            if failure == "check_failed":
                raise subprocess.CalledProcessError(1, args)
            return
        cfg = Path(env["MISE_CONFIG_DIR"])
        write_bundle(cfg, b"new graph\n")
        lock = cfg / "mise.lock"
        if failure == "command":
            raise subprocess.CalledProcessError(1, args)
        if failure == "missing_tool":
            lock.write_text(lock.read_text().replace('tools."pypi:example"', 'tools."pypi:other"'))
        elif failure == "missing_graph":
            lock.write_text("\n".join(line for line in lock.read_text().splitlines() if not line.startswith("uv =")))
        elif failure == "digest":
            (cfg / "locks/example/1.0/uv.lock").write_bytes(b"corrupt\n")

    monkeypatch.setattr(mise_refresh, "run_lock", run)
    with pytest.raises((ValueError, subprocess.CalledProcessError)):
        mise_refresh.refresh(tmp_path)
    assert bundle(source / "mise.lock") == before
    assert all(not p.exists() for p in staging)


def test_validate_rejects_orphan_tools_graphs_and_unpinned_pypi_python(tmp_path: Path) -> None:
    write_bundle(tmp_path)
    config, lock = tmp_path / "config.toml", tmp_path / "mise.lock"
    original_lock = lock.read_text()

    lock.write_text(original_lock + '[[tools.retired]]\nversion = "0.1"\n')
    with pytest.raises(ValueError, match=r"retired: orphan tool in mise\.lock"):
        mise_refresh.validate(tmp_path)

    lock.write_text(original_lock)
    orphan_graph = tmp_path / "locks/retired/0.1"
    orphan_graph.mkdir(parents=True)
    (orphan_graph / "uv.lock").write_bytes(b"stale\n")
    with pytest.raises(ValueError, match=r"Orphan mise lock graph directories: locks/retired/0\.1"):
        mise_refresh.validate(tmp_path)
    mise_refresh.validate(tmp_path, check_orphan_graphs=False)
    (orphan_graph / "uv.lock").unlink()
    orphan_graph.rmdir()
    orphan_graph.parent.rmdir()

    config.write_text(config.read_text() + 'python = "3.14"\n')
    lock.write_text(
        original_lock
        + '[[tools.python]]\nversion = "3.14.10"\n'
        + '[tools.python."platforms.linux-x64"]\nurl = "https://example.org/py-linux"\nchecksum = "sha256:py-linux"\n'
    )
    with pytest.raises(ValueError, match=r"python: missing sha256 checksum for macos-arm64"):
        mise_refresh.validate(tmp_path)
    lock.write_text(
        lock.read_text()
        + '[tools.python."platforms.macos-arm64"]\nurl = "https://example.org/py-macos"\nchecksum = "sha256:py-macos"\n'
    )
    with pytest.raises(ValueError, match=r"pypi:example: missing python = '3\.14'"):
        mise_refresh.validate(tmp_path)
    config.write_text(
        config.read_text().replace(
            '"pypi:example" = "latest"', '"pypi:example" = {version = "latest", python = "3.14"}'
        )
    )
    with pytest.raises(ValueError, match=r"pypi:example: lock options missing python = '3\.14'"):
        mise_refresh.validate(tmp_path)
    lock.write_text(
        lock.read_text().replace(
            '[[tools."pypi:example"]]\nversion = "1.0"\n',
            '[[tools."pypi:example"]]\nversion = "1.0"\noptions = {python = "3.14"}\n',
        )
    )
    mise_refresh.validate(tmp_path)

    # Reject duplicate locked versions or stale entries missing specifiers alongside specifier-bearing ones.
    dup_lock = lock.read_text() + (
        '[[tools.python]]\nversion = "3.14.11"\n'
        '[tools.python."platforms.linux-x64"]\nurl = "https://example.org/py2-linux"\nchecksum = "sha256:py2-linux"\n'
        '[tools.python."platforms.macos-arm64"]\nurl = "https://example.org/py2-macos"\nchecksum = "sha256:py2-macos"\n'
    )
    lock.write_text(dup_lock)
    with pytest.raises(ValueError, match=r"python: multiple locked versions \(3\.14\.10, 3\.14\.11\)"):
        mise_refresh.validate(tmp_path)

    # Same-version platform-split entries remain valid, while stale entries missing specifiers fail.
    split_lock = original_lock.replace(
        '[[tools.native]]\nversion = "2.0"\n'
        '[tools.native."platforms.linux-x64"]\nurl = "https://example.org/linux"\nchecksum = "sha256:linux"\n'
        '[tools.native."platforms.macos-arm64"]\nurl = "https://example.org/macos"\nchecksum = "sha256:macos"\n',
        '[[tools.native]]\nversion = "2.0"\nspecifiers = ["latest"]\n'
        '[tools.native."platforms.linux-x64"]\nurl = "https://example.org/linux"\nchecksum = "sha256:linux"\n'
        '[[tools.native]]\nversion = "2.0"\nspecifiers = ["latest"]\n'
        '[tools.native."platforms.macos-arm64"]\nurl = "https://example.org/macos"\nchecksum = "sha256:macos"\n',
    )
    config.write_text(CONFIG)
    lock.write_text(split_lock)
    mise_refresh.validate(tmp_path)

    lock.write_text(
        split_lock.replace(
            '[[tools.native]]\nversion = "2.0"\nspecifiers = ["latest"]\n[tools.native."platforms.macos-arm64"]',
            '[[tools.native]]\nversion = "2.0"\n[tools.native."platforms.macos-arm64"]',
        )
    )
    with pytest.raises(ValueError, match=r"native: stale lock entry without specifiers"):
        mise_refresh.validate(tmp_path)

    # npm: tools require an aube lock graph entry.
    config.write_text(CONFIG + '"npm:tool" = "1.0.0"\n')
    lock.write_text(original_lock + '[[tools."npm:tool"]]\nversion = "1.0.0"\n')
    with pytest.raises(ValueError, match=r"npm:tool: missing dependency graph"):
        mise_refresh.validate(tmp_path)


def test_refresh_tool_retires_old_graph_and_resolves_symlinked_tempdir(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    source = tmp_path / "dot_config/mise"
    write_bundle(source)
    untouched = (source / "mise.lock").read_text().split("[[tools.native]]")[1]
    real_tmp = tmp_path / "real-tmp"
    real_tmp.mkdir()
    link_tmp = tmp_path / "link-tmp"
    link_tmp.symlink_to(real_tmp)
    seen: list[tuple[Path, str]] = []

    class FakeTempDir:
        def __init__(self, **_kw: object) -> None:
            pass

        def __enter__(self) -> str:
            return str(link_tmp)

        def __exit__(self, *_a: object) -> None:
            pass

    def run(args: list[str], *, env: dict[str, str], timeout: float, cwd: Path) -> None:
        assert timeout > 0
        seen.append((cwd, env["MISE_TRUSTED_CONFIG_PATHS"]))
        if "--check" in args:
            return
        assert args[-2:] == ["--bump", "pypi:example"]
        cfg = Path(env["MISE_CONFIG_DIR"])
        old = cfg / "locks/example/1.0"
        new = old.parent / "2.0"
        old.rename(new)
        lock = cfg / "mise.lock"
        lock.write_text(lock.read_text().replace('"1.0"\nuv', '"2.0"\nuv', 1).replace("example/1.0", "example/2.0"))

    monkeypatch.setattr(mise_refresh.tempfile, "TemporaryDirectory", FakeTempDir)
    monkeypatch.setattr(mise_refresh, "run_lock", run)
    mise_refresh.refresh(tmp_path, tools=["pypi:example"])

    lock = (source / "mise.lock").read_text()
    assert 'version = "2.0"\nuv = {path = "locks/example/2.0"' in lock
    assert lock.split("[[tools.native]]")[1] == untouched
    assert not (source / "locks/example/1.0").exists()
    resolved = real_tmp.resolve()
    assert seen == [(resolved, str(resolved)), (resolved, str(resolved))]
    bundle(source / "mise.lock")


@pytest.mark.parametrize(
    ("arguments", "message"),
    [
        (["--bump", "--tool", "native"], "not allowed with argument"),
        (["--tool", "pypi:missing"], "undeclared tools pypi:missing"),
        (["--tool", "pypi:example@2.0"], "undeclared tools pypi:example@2.0"),
    ],
)
def test_main_rejects_invalid_selections_before_resolving(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    arguments: list[str],
    message: str,
) -> None:
    source = tmp_path / "dot_config/mise"
    write_bundle(source)
    before = bundle(source / "mise.lock")
    monkeypatch.setattr(
        mise_refresh, "run_lock", lambda *_a, **_k: (_ for _ in ()).throw(AssertionError("reached mise"))
    )
    monkeypatch.setattr(mise_refresh, "ROOT", tmp_path)
    monkeypatch.setattr(sys, "argv", ["mise_refresh", *arguments])
    with pytest.raises(SystemExit) as exit_info:
        mise_refresh.main()
    assert exit_info.value.code == 2
    assert message in capsys.readouterr().err
    assert bundle(source / "mise.lock") == before


@pytest.mark.parametrize(
    ("bump", "tools", "message"),
    [(True, ["native"], "either bump"), (False, ["pypi:missing"], "declare the tool")],
)
def test_refresh_rejects_invalid_selections(tmp_path: Path, *, bump: bool, tools: list[str], message: str) -> None:
    write_bundle(tmp_path / "dot_config/mise")
    with pytest.raises(ValueError, match=message):
        mise_refresh.refresh(tmp_path, bump=bump, tools=tools)


def test_run_lock_closes_stdin_raises_nonzero_and_terminates_on_timeout(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    mise_refresh.run_lock(
        [sys.executable, "-c", "import sys; assert sys.stdin.read() == ''"], cwd=tmp_path, env=dict(os.environ)
    )
    with pytest.raises(subprocess.CalledProcessError) as exc_info:
        mise_refresh.run_lock([sys.executable, "-c", "raise SystemExit(4)"], cwd=tmp_path, env=dict(os.environ))
    assert exc_info.value.returncode == 4

    monkeypatch.setattr(process_module, "_TERMINATION_GRACE_SECONDS", 0.2)
    with pytest.raises(subprocess.TimeoutExpired):
        mise_refresh.run_lock(
            [sys.executable, "-c", "import time; time.sleep(30)"], cwd=tmp_path, env=dict(os.environ), timeout=0.15
        )
