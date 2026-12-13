"""Capture the global mise lock and its referenced native dependency files."""

from __future__ import annotations

import argparse
import hashlib
import sys
import tomllib
from pathlib import Path

from fmind_dot.private_files import write_atomic_file

_GRAPH_FILES = {
    "uv": ("pyproject.toml", "uv.lock"),
    "aube": ("package.json", "aube-lock.yaml"),
}
# Revisions 4 (mise 2026.11.1+) and 5 (mise 2026.12.5+) share the uv graph layout; older/unknown revisions fail closed.
LOCK_REVISIONS = frozenset({4, 5})


def _sha256(raw: bytes) -> str:
    return f"sha256:{hashlib.sha256(raw.replace(b'\r\n', b'\n')).hexdigest()}"


def _has_symlink(root: Path, relative: Path) -> bool:
    return any((root / parent).is_symlink() for parent in (relative, *relative.parents))


def _bundle_path(root: Path, relative: Path) -> Path:
    if _has_symlink(root, relative):
        raise ValueError(f"Lock bundle paths must not use symlinks: {relative}")
    return root / relative


def _collect_entry_graphs(lock_dir: Path, entry: dict[str, object], files: dict[Path, bytes], *, verify: bool) -> None:
    for bk, names in _GRAPH_FILES.items():
        if bk not in entry:
            continue
        if not isinstance(g := entry[bk], dict) or any(not isinstance(g.get(k), str) for k in ("path", "digest")):
            raise ValueError("Dependency references must contain string path and digest fields")
        rel = Path(g["path"])
        if rel.is_absolute() or len(rel.parts) < 2 or rel.parts[0] != "locks" or ".." in rel.parts:
            raise ValueError(f"Dependency path must remain under locks/: {rel}")
        for name in names:
            target = _bundle_path(lock_dir, path := rel / name)
            if verify or target.exists():
                files[path] = target.read_bytes()
        if verify and g["digest"] != _sha256(files[rel / names[1]]):
            raise ValueError(f"Dependency digest mismatch: {rel}; run mise lock --global")


def bundle(lock: Path, *, verify: bool = True) -> dict[Path, bytes]:
    """Read a lock bundle; allow damaged graphs only when repairing a destination."""
    content = _bundle_path(lock.parent, Path(lock.name)).read_bytes()
    doc = tomllib.loads(content.decode())
    if doc.get("lockfile_version") not in LOCK_REVISIONS:
        expected = " or ".join(str(rev) for rev in sorted(LOCK_REVISIONS))
        raise ValueError(f"Unsupported mise lock format; expected revision {expected}")
    files = {Path(lock.name): content}
    if not isinstance(tools := doc.get("tools"), dict):
        # TOML lockfile schema error, not a caller TypeError.
        raise ValueError("mise lock must contain a tools table")  # noqa: TRY004
    for entries in tools.values():
        if not isinstance(entries, list) or any(not isinstance(e, dict) for e in entries):
            raise ValueError("mise lock tools must contain arrays of version tables")
        for entry in entries:
            _collect_entry_graphs(lock.parent, entry, files, verify=verify)
    return files


def _rmdir_empty(parent: Path, stop: Path) -> None:
    while parent != stop and not any(parent.iterdir()):
        parent.rmdir()
        parent = parent.parent


def capture(source: Path, destination: Path) -> None:
    """Copy referenced files, write the lock last, then retire old references."""
    lock = Path(destination.name)
    incoming = {lock if p == Path(source.name) else p: c for p, c in bundle(source).items()}
    previous = bundle(destination, verify=False) if destination.exists() else {}
    targets = {rel: _bundle_path(destination.parent, rel) for rel in incoming}
    for rel in sorted(incoming, key=lambda path: path == lock):
        targets[rel].parent.mkdir(parents=True, exist_ok=True)
        write_atomic_file(targets[rel], incoming[rel], mode=0o644)
    for rel in previous.keys() - incoming.keys():
        (target := destination.parent / rel).unlink()
        _rmdir_empty(target.parent, destination.parent)


def retire(lock: Path) -> list[Path]:
    """Remove deployed graph directories that the lock no longer references."""
    referenced = {p.parent for p in bundle(lock, verify=False) if p.parts[:1] == ("locks",)}
    generated = {name for names in _GRAPH_FILES.values() for name in names}
    if (locks := lock.parent / "locks").is_symlink() or not locks.is_dir():
        return []
    retired = []
    for d in sorted(locks.rglob("*")):
        rel = d.relative_to(lock.parent)
        if rel not in referenced and not _has_symlink(lock.parent, rel) and d.is_dir():
            entries = list(d.iterdir())
            if entries and all(not e.is_symlink() and e.is_file() and e.name in generated for e in entries):
                for entry in entries:
                    entry.unlink()
                d.rmdir()
                _rmdir_empty(d.parent, locks)
                retired.append(rel)
    return retired


def main() -> int:
    """Retire unreferenced dependency graphs next to a deployed global lock."""
    parser = argparse.ArgumentParser(description=__doc__, allow_abbrev=False, suggest_on_error=True)
    parser.add_argument("lock", type=Path, help="deployed global mise.lock")
    lock = parser.parse_args().lock
    try:
        for rel in retire(lock):
            sys.stdout.write(f"Retired {lock.parent / rel}\n")
    except (OSError, ValueError) as error:
        sys.stderr.write(f"Cannot retire mise dependency graphs: {error}\n")
        return 1
    return 0


if __name__ == "__main__":
    raise SystemExit(main())
