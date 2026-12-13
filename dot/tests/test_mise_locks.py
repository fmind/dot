from __future__ import annotations

import hashlib
from pathlib import Path

import pytest

from dot_tasks.mise_locks import bundle, capture, retire


def _lock(root: Path, version: str = "1.0", *, revision: int = 4) -> Path:
    directory = root / "locks" / "example" / version
    directory.mkdir(parents=True)
    (directory / "pyproject.toml").write_text("# Generated manifest\n")
    content = b"# Generated lock\n"
    (directory / "uv.lock").write_bytes(content)
    digest = hashlib.sha256(content).hexdigest()
    lock = root / "mise.lock"
    lock.write_text(
        f'lockfile_version = {revision}\n[[tools.example]]\nversion = "{version}"\n'
        f'uv = {{ path = "locks/example/{version}", digest = "sha256:{digest}" }}\n'
    )
    return lock


def test_capture_updates_graphs_and_retires_only_previous_references(tmp_path: Path) -> None:
    source = _lock(tmp_path / "live", "2.0")
    destination = _lock(tmp_path / "managed")
    personal = destination.parent / "locks/personal.txt"
    personal.write_text("keep")

    capture(source, destination)
    assert bundle(destination) == bundle(source)
    assert not (destination.parent / "locks/example/1.0").exists()
    assert personal.read_text() == "keep"
    capture(source, destination)
    assert bundle(destination) == bundle(source)


@pytest.mark.parametrize("failure", ["missing", "digest", "escape", "symlink"])
def test_capture_rejects_invalid_graph_before_writing(tmp_path: Path, failure: str) -> None:
    source = _lock(tmp_path / "live")
    destination = _lock(tmp_path / "managed", "0.9")
    before = bundle(destination)
    graph = source.parent / "locks/example/1.0/uv.lock"
    if failure == "missing":
        graph.unlink()
    elif failure == "digest":
        graph.write_text("corrupted")
    elif failure == "escape":
        source.write_text(source.read_text().replace("locks/example/1.0", "../outside"))
    else:
        graph.rename(tmp_path / "outside")
        graph.symlink_to(tmp_path / "outside")

    with pytest.raises((OSError, ValueError)):
        capture(source, destination)
    assert bundle(destination) == before


def test_capture_accepts_crlf_hash_normalization(tmp_path: Path) -> None:
    source = _lock(tmp_path / "live")
    graph = source.parent / "locks/example/1.0/uv.lock"
    graph.write_bytes(graph.read_bytes().replace(b"\n", b"\r\n"))
    destination = _lock(tmp_path / "managed", "0.9")
    capture(source, destination)
    assert bundle(destination) == bundle(source)


@pytest.mark.parametrize(
    "linked", ["locks", "locks/example", "locks/example/2.0", "locks/example/2.0/uv.lock", "mise.lock"]
)
def test_capture_rejects_destination_symlinks_before_any_writes(tmp_path: Path, linked: str) -> None:
    source = _lock(tmp_path / "live", "2.0")
    # Capture writes graphs in lock order: this valid graph precedes the unsafe one; neither may be written.
    early = source.parent / "locks/aaa/1.0"
    early.mkdir(parents=True)
    (early / "pyproject.toml").write_text("# Generated manifest\n")
    content = b"# Generated lock\n"
    (early / "uv.lock").write_bytes(content)
    aaa = f'[[tools.aaa]]\nuv = {{ path = "locks/aaa/1.0", digest = "sha256:{hashlib.sha256(content).hexdigest()}" }}\n'
    source.write_text(source.read_text().replace("[[tools.example]]", aaa + "[[tools.example]]", 1))
    assert list(bundle(source))[1] == Path("locks/aaa/1.0/pyproject.toml")  # mise.lock is written last.
    destination = tmp_path / "managed/mise.lock"
    destination.parent.mkdir()
    previous = b"lockfile_version = 4\n[tools]\n"
    destination.write_bytes(previous)
    outside = tmp_path / "outside"
    outside.mkdir()
    (outside / "uv.lock").write_text("preserve personal graph\n")
    (outside / "mise.lock").write_bytes(previous)
    before = {path.name: path.read_bytes() for path in outside.iterdir()}
    target = destination.parent / linked
    target.parent.mkdir(parents=True, exist_ok=True)
    if linked == "mise.lock":
        target.unlink()
    target.symlink_to(outside / target.name if target.suffix == ".lock" else outside)

    with pytest.raises(ValueError, match="symlinks"):
        capture(source, destination)

    assert destination.read_bytes() == previous
    assert {path.name: path.read_bytes() for path in outside.iterdir()} == before
    assert not (destination.parent / "locks/aaa/1.0").exists()


@pytest.mark.parametrize(
    "body",
    ["tools = []", '[tools]\nexample = "invalid"', '[[tools.example]]\nuv = "invalid"'],
)
def test_bundle_rejects_malformed_structure(tmp_path: Path, body: str) -> None:
    lock = tmp_path / "mise.lock"
    lock.write_text("lockfile_version = 4\n" + body)
    with pytest.raises(ValueError, match=r"table|references"):
        bundle(lock)


@pytest.mark.parametrize("revision", [4, 5])
def test_capture_accepts_supported_lock_revisions(tmp_path: Path, revision: int) -> None:
    source = _lock(tmp_path / "live", "2.0", revision=revision)
    destination = _lock(tmp_path / "managed", "1.0")
    capture(source, destination)
    assert bundle(destination) == bundle(source)


@pytest.mark.parametrize("bad_revision", [3, 6])
def test_capture_rejects_another_lock_revision(tmp_path: Path, bad_revision: int) -> None:
    source = _lock(tmp_path / "live")
    destination = _lock(tmp_path / "managed")
    before = bundle(destination)
    source.write_bytes(f"lockfile_version = {bad_revision}\n[tools]\n".encode())
    with pytest.raises(ValueError, match="expected revision 4 or 5"):
        capture(source, destination)
    assert bundle(destination) == before


@pytest.mark.parametrize("damage", ["missing", "digest"])
def test_capture_repairs_damaged_destination(tmp_path: Path, damage: str) -> None:
    source = _lock(tmp_path / "live")
    destination = _lock(tmp_path / "managed")
    graph = destination.parent / "locks/example/1.0/uv.lock"
    if damage == "missing":
        graph.unlink()
    else:
        graph.write_text("damaged\n")
    capture(source, destination)
    assert bundle(destination) == bundle(source)


def test_retire_removes_only_unreferenced_generated_graphs(tmp_path: Path) -> None:
    lock = _lock(tmp_path, "2.0")
    stale = tmp_path / "locks/example/1.0"
    stale.mkdir()
    (stale / "uv.lock").write_text("old")
    retired_tool = tmp_path / "locks/removed/0.1"
    retired_tool.mkdir(parents=True)
    (retired_tool / "uv.lock").write_text("old")
    nested = tmp_path / "locks/mise.local/pypi-example/1.0"
    nested.mkdir(parents=True)
    (nested / "pyproject.toml").write_text("# Generated manifest\n")
    (nested / "uv.lock").write_text("old")
    personal = tmp_path / "locks/personal/0.1"
    personal.mkdir(parents=True)
    (personal / "notes.txt").write_text("keep")
    (tmp_path / "locks/personal.txt").write_text("keep")

    assert retire(lock) == [
        Path("locks/example/1.0"),
        Path("locks/mise.local/pypi-example/1.0"),
        Path("locks/removed/0.1"),
    ]
    assert not stale.exists()
    assert not (tmp_path / "locks/mise.local").exists()
    assert not retired_tool.parent.exists()
    assert (personal / "notes.txt").read_text() == "keep"
    assert (tmp_path / "locks/personal.txt").read_text() == "keep"
    assert bundle(lock)
    assert retire(lock) == []


@pytest.mark.parametrize("linked", ["locks", "locks/personal", "locks/personal/1.0"])
def test_retire_preserves_graphs_under_symlinked_directories(tmp_path: Path, linked: str) -> None:
    deployed = tmp_path / "deployed"
    deployed.mkdir()
    lock = deployed / "mise.lock"
    lock.write_text("lockfile_version = 4\n[tools]\n")
    target = deployed / linked
    target.parent.mkdir(parents=True, exist_ok=True)
    outside = tmp_path / "outside"
    outside.mkdir()
    target.symlink_to(outside, target_is_directory=True)
    graph = deployed / "locks/personal/1.0/uv.lock"
    graph.parent.mkdir(parents=True, exist_ok=True)
    graph.write_text("keep")

    assert retire(lock) == []
    assert target.is_symlink()
    assert graph.read_text() == "keep"


def test_bundle_capture_and_retire_handle_aube_graphs(tmp_path: Path) -> None:
    live = tmp_path / "live"
    old_graph = live / "locks/npm-demo/1.0"
    old_graph.mkdir(parents=True)
    (old_graph / "package.json").write_text('{"dependencies":{"demo":"1.0"}}\n')
    aube_bytes = b"packages: {}\n"
    (old_graph / "aube-lock.yaml").write_bytes(aube_bytes)
    digest = hashlib.sha256(aube_bytes).hexdigest()
    source = live / "mise.lock"
    source.write_text(
        'lockfile_version = 5\n[[tools."npm:demo"]]\nversion = "1.0"\n'
        f'aube = {{ path = "locks/npm-demo/1.0", digest = "sha256:{digest}" }}\n'
    )
    destination = _lock(tmp_path / "managed", "0.9", revision=5)

    capture(source, destination)
    assert bundle(destination) == bundle(source)
    assert (destination.parent / "locks/npm-demo/1.0/aube-lock.yaml").read_bytes() == aube_bytes
    assert retire(destination) == []


def test_capture_preserves_destination_when_filenames_differ(tmp_path: Path) -> None:
    source = _lock(tmp_path / "live", "2.0")
    destination = tmp_path / "managed/custom.lock"

    capture(source, destination)

    assert destination.read_bytes() == source.read_bytes()
    assert (destination.parent / "locks/example/2.0/uv.lock").is_file()
    source_v3 = _lock(tmp_path / "live-v3", "3.0")
    capture(source_v3, destination)
    assert destination.read_bytes() == source_v3.read_bytes()
    assert not (destination.parent / "locks/example/2.0").exists()
