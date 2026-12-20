from __future__ import annotations

import json
import sys
from pathlib import Path

import pytest

from dot_tasks import mise_refresh
from fmind_dot.errors import DotError

CONFIG = """[settings]
lockfile_platforms = ["linux-x64", "macos-arm64"]
[tools]
"pypi:example" = { version = "latest", python = "3.15" }
native = "latest"
python = "3.15"
"""


def write_bundle(directory: Path, *, locks_name: str = "exact_locks", content: bytes = b"old graph\n") -> None:
    directory.mkdir(parents=True, exist_ok=True)
    (directory / "config.toml").write_text(CONFIG, encoding="utf-8")
    graph = directory / locks_name / "example/1.0"
    graph.mkdir(parents=True, exist_ok=True)
    (graph / "uv.lock").write_bytes(content)
    (graph / "pyproject.toml").write_text("[project]\nname='example'\n", encoding="utf-8")
    (directory / "mise.lock").write_text(
        'lockfile_version = 5\n[[tools."pypi:example"]]\nversion = "1.0"\n'
        'options = {python = "3.15"}\n'
        'uv = {path = "locks/example/1.0", digest = "sha256:abc"}\n'
        '[[tools.native]]\nversion = "2.0"\n'
        '[[tools.python]]\nversion = "3.15.3"\n',
        encoding="utf-8",
    )


def _sidecars_json(cfg: Path, rel: str = "locks/example/1.0") -> str:
    return json.dumps([{"lockfile": str(cfg / "mise.lock"), "root": str(cfg / "locks"), "sidecars": [{"path": rel}]}])


def test_refresh_isolates_env_and_syncs_sidecars_and_prunes_stale(
    tmp_path: Path, monkeypatch: pytest.MonkeyPatch
) -> None:
    source = tmp_path / "dot_config/mise"
    write_bundle(source)
    stale = source / "exact_locks/example/0.9"
    stale.mkdir(parents=True)
    (stale / "uv.lock").write_bytes(b"stale\n")

    monkeypatch.setenv("MISE_MINIMUM_RELEASE_AGE", "0")
    monkeypatch.setenv("MISE_LOCKFILE_PLATFORMS", "linux-arm64")
    monkeypatch.setenv("MISE_IGNORED_CONFIG_PATHS", str(tmp_path))

    commands: list[list[str]] = []

    def fake_run(cmd: list[str], *, cwd: Path, env: dict[str, str], timeout: float = 0) -> str:
        assert timeout > 0
        assert cwd == Path(env["MISE_CONFIG_DIR"])
        assert env["MISE_LOCKED"] == "0"
        assert "MISE_MINIMUM_RELEASE_AGE" not in env
        assert "MISE_LOCKFILE_PLATFORMS" not in env
        assert "MISE_IGNORED_CONFIG_PATHS" not in env
        commands.append(list(cmd))
        if "--sidecars" in cmd:
            return _sidecars_json(cwd, "locks/example/2.0")
        if "--check" not in cmd:
            write_bundle(cwd, locks_name="locks", content=b"refreshed graph\n")
            (cwd / "locks/example/1.0").rename(cwd / "locks/example/2.0")
            lock = cwd / "mise.lock"
            lock.write_text(lock.read_text().replace("example/1.0", "example/2.0"), encoding="utf-8")
        return ""

    monkeypatch.setattr(mise_refresh, "run_lock", fake_run)
    mise_refresh.refresh(tmp_path, bump=True)

    assert commands == [
        ["mise", "lock", "--global", "--yes", "--bump"],
        ["mise", "lock", "--global", "--check"],
        ["mise", "lock", "--global", "--sidecars", "--json"],
    ]
    assert (source / "exact_locks/example/2.0/uv.lock").read_bytes() == b"refreshed graph\n"
    assert not stale.exists()
    assert not (source / "exact_locks/example/1.0").exists()


def test_refresh_failure_preserves_existing_bundle(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    source = tmp_path / "dot_config/mise"
    write_bundle(source)
    before = (source / "mise.lock").read_text(encoding="utf-8")

    def fake_run(cmd: list[str], *, cwd: Path, env: dict[str, str], timeout: float = 0) -> str:
        del cwd, env, timeout
        raise DotError(f"failed: {cmd}")

    monkeypatch.setattr(mise_refresh, "run_lock", fake_run)
    with pytest.raises(DotError, match="failed"):
        mise_refresh.refresh(tmp_path)
    assert (source / "mise.lock").read_text(encoding="utf-8") == before


def test_validate_checks_pypi_python_pin_and_orphans(tmp_path: Path) -> None:
    write_bundle(tmp_path)
    mise_refresh.validate(tmp_path)

    lock_path = tmp_path / "mise.lock"
    orig_lock = lock_path.read_text(encoding="utf-8")
    lock_path.write_text(orig_lock + '[[tools.retired]]\nversion = "0.1"\n', encoding="utf-8")
    with pytest.raises(ValueError, match=r"retired: orphan tool in mise\.lock"):
        mise_refresh.validate(tmp_path)

    lock_path.write_text(orig_lock, encoding="utf-8")
    orphan = tmp_path / "exact_locks/retired/0.1"
    orphan.mkdir(parents=True)
    (orphan / "uv.lock").write_bytes(b"stale\n")
    with pytest.raises(ValueError, match=r"Orphan mise lock graph directories: exact_locks/retired/0\.1"):
        mise_refresh.validate(tmp_path)
    mise_refresh.validate(tmp_path, check_orphan_graphs=False)
    (orphan / "uv.lock").unlink()
    orphan.rmdir()
    orphan.parent.rmdir()

    cfg_path = tmp_path / "config.toml"
    cfg_path.write_text(CONFIG.replace('python = "3.15" }', "}"), encoding="utf-8")
    with pytest.raises(ValueError, match=r"pypi:example: missing python = '3\.15'"):
        mise_refresh.validate(tmp_path)


def test_parse_sidecars_rejects_path_escape(tmp_path: Path) -> None:
    bad = json.dumps([{"sidecars": [{"path": "../escape"}]}])
    with pytest.raises(ValueError, match="escapes mise config directory"):
        mise_refresh._parse_sidecars(bad, tmp_path)


def test_check_global_stages_exact_locks_as_locks(tmp_path: Path, monkeypatch: pytest.MonkeyPatch) -> None:
    source = tmp_path / "dot_config/mise"
    write_bundle(source)
    seen: list[list[str]] = []

    def fake_run(cmd: list[str], *, cwd: Path, env: dict[str, str], timeout: float = 0) -> str:
        del env, timeout
        assert (cwd / "locks/example/1.0/uv.lock").is_file()
        assert not (cwd / "exact_locks").exists()
        seen.append(list(cmd))
        return ""

    monkeypatch.setattr(mise_refresh, "run_lock", fake_run)
    mise_refresh.check_global(tmp_path)
    assert seen == [["mise", "lock", "--global", "--check"]]


@pytest.mark.parametrize(
    ("arguments", "message"),
    [
        (["--bump", "--tool", "native"], "not allowed with argument"),
        (["--tool", "pypi:missing"], "undeclared tools pypi:missing"),
    ],
)
def test_main_rejects_invalid_selections(
    tmp_path: Path,
    monkeypatch: pytest.MonkeyPatch,
    capsys: pytest.CaptureFixture[str],
    arguments: list[str],
    message: str,
) -> None:
    write_bundle(tmp_path / "dot_config/mise")
    monkeypatch.setattr(mise_refresh, "ROOT", tmp_path)
    monkeypatch.setattr(sys, "argv", ["mise_refresh", *arguments])
    with pytest.raises(SystemExit) as exit_info:
        mise_refresh.main()
    assert exit_info.value.code == 2
    assert message in capsys.readouterr().err
