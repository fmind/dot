"""Atomic file publication and dir_fd-pinned permission helpers."""

from __future__ import annotations

import contextlib
import os
import stat
import tempfile
from collections.abc import Sequence
from pathlib import Path

from fmind_dot.errors import DotError

_DIR_FLAGS = os.O_RDONLY | getattr(os, "O_DIRECTORY", 0) | os.O_NOFOLLOW | os.O_NONBLOCK


class OwnershipError(PermissionError):
    """Raised when an inspected file or directory is not owned by the current user."""


def open_owned_dir(directory: Path) -> tuple[int, os.stat_result]:
    """Open an existing user-owned directory without following symlinks."""
    fd = os.open(directory, _DIR_FLAGS)
    try:
        info = os.fstat(fd)
        if not stat.S_ISDIR(info.st_mode):
            raise NotADirectoryError(str(directory))
        if info.st_uid != os.getuid():
            raise OwnershipError(f"{directory}: not owned by current user")
    except BaseException:
        os.close(fd)
        raise
    return fd, info


def reject_symlink_path(path: Path, home: Path | None, label: str) -> None:
    """Refuse symlinks at ``path`` or any intermediate ancestor inside ``home``."""
    if home is not None and path.is_relative_to(home):
        current = home
        for part in path.relative_to(home).parts:
            current = current / part
            if current.is_symlink():
                raise DotError(f"refusing symlinked {label}: {current}")
        return
    if path.is_symlink():
        raise DotError(f"refusing symlinked {label}: {path}")


def lstat_regular(path: Path, *, label: str) -> os.stat_result | None:
    """Return lstat info for a regular file, None if absent, or raise DotError on symlinks/special files."""
    try:
        info = path.lstat()
    except FileNotFoundError:
        return None
    if stat.S_ISLNK(info.st_mode):
        raise DotError(f"refusing symlinked {label}: {path}")
    if not stat.S_ISREG(info.st_mode):
        raise DotError(f"refusing non-regular {label}: {path}")
    return info


def _repair_regular(
    target: Path | str, current_mode: int, *, expected_mode: int = 0o600, dir_fd: int | None = None
) -> str | None:
    open_mode = os.O_WRONLY if (current_mode & 0o400 == 0 and current_mode & 0o200) else os.O_RDONLY
    try:
        fd = os.open(target, open_mode | os.O_NOFOLLOW | os.O_NONBLOCK, dir_fd=dir_fd)
    except OSError:
        return "repair failed"
    try:
        info = os.fstat(fd)
        if not stat.S_ISREG(info.st_mode):
            return "not a regular file"
        if info.st_uid != os.getuid():
            return "not owned by current user"
        os.fchmod(fd, expected_mode)
    except OSError:
        return "repair failed"
    finally:
        os.close(fd)
    return None


def repair_regular_file(path: Path, current_mode: int, *, expected_mode: int = 0o600) -> str | None:
    """Repair permissions on a regular user-owned file without following symlinks."""
    return _repair_regular(path, current_mode, expected_mode=expected_mode)


def repair_file_in_dir(dir_fd: int, name: str, current_mode: int, *, expected_mode: int = 0o600) -> str | None:
    """Repair permissions on one regular user-owned file pinned to an open dir_fd."""
    return _repair_regular(name, current_mode, expected_mode=expected_mode, dir_fd=dir_fd)


def _unlink_regular_in_dir(dir_fd: int, directory: Path, name: str) -> str | None:
    try:
        info = os.lstat(name, dir_fd=dir_fd)
    except FileNotFoundError:
        return None
    except OSError as error:
        return f"{directory}/{name}: unable to inspect ({error.strerror or error.__class__.__name__})"
    if not stat.S_ISREG(info.st_mode) or info.st_uid != os.getuid():
        return f"{directory}/{name}: refused to remove non-regular or foreign file"
    try:
        os.unlink(name, dir_fd=dir_fd)
    except FileNotFoundError:
        return None
    except OSError as error:
        return f"{directory}/{name}: failed to remove ({error.strerror or error.__class__.__name__})"
    return None


def _tighten_entry_in_dir(dir_fd: int, directory: Path, name: str) -> str | None:
    try:
        info = os.lstat(name, dir_fd=dir_fd)
    except FileNotFoundError:
        return None
    except OSError as error:
        return f"{directory}/{name}: unable to inspect ({error.strerror or error.__class__.__name__})"
    if stat.S_ISDIR(info.st_mode):
        return None
    if not stat.S_ISREG(info.st_mode):
        return f"{directory}/{name}: skipped non-regular entry"
    if info.st_uid != os.getuid():
        return f"{directory}/{name}: not owned by current user"
    current = stat.S_IMODE(info.st_mode)
    if current & ~0o600 and (err := repair_file_in_dir(dir_fd, name, current, expected_mode=0o600)) is not None:
        return f"{directory}/{name}: {err}"
    return None


def tighten_private_dir(directory: Path, *, unlink_names: Sequence[str] = ()) -> list[str]:
    """Enforce 0700 on a credential directory and 0600 on its regular files using one dir_fd."""
    try:
        dir_fd, dir_info = open_owned_dir(directory)
    except FileNotFoundError:
        return []
    except NotADirectoryError:
        return [f"{directory}: not a directory"]
    except PermissionError as error:
        return [str(error)]
    except OSError as error:
        return [f"{directory}: unable to open safely ({error.strerror or error.__class__.__name__})"]

    issues: list[str] = []
    try:
        if stat.S_IMODE(dir_info.st_mode) & ~0o700:
            try:
                os.fchmod(dir_fd, 0o700)
            except OSError as error:
                issues.append(f"{directory}: failed to chmod 0700 ({error.strerror or error.__class__.__name__})")
        issues.extend(issue for name in unlink_names if (issue := _unlink_regular_in_dir(dir_fd, directory, name)))
        try:
            # Pin listing to the open dir_fd (Path.iterdir cannot accept a file descriptor).
            names = sorted(os.listdir(dir_fd))
        except OSError as error:
            issues.append(f"{directory}: unable to list ({error.strerror or error.__class__.__name__})")
            return issues
        issues.extend(issue for name in names if (issue := _tighten_entry_in_dir(dir_fd, directory, name)))
    finally:
        os.close(dir_fd)
    return issues


def write_atomic_file(path: Path, content: bytes, *, mode: int) -> None:
    """Replace a file atomically after writing, setting permissions, and syncing it."""
    if path.is_symlink():
        raise OSError(f"refusing to overwrite symlink: {path}")
    # mkstemp creates the file with 0600 in the target directory, so the replace stays atomic.
    descriptor, name = tempfile.mkstemp(prefix=f".{path.name}.", suffix=".tmp", dir=path.parent)
    temporary = Path(name)
    try:
        with os.fdopen(descriptor, "wb") as stream:
            stream.write(content)
            stream.flush()
            os.fchmod(stream.fileno(), mode)
            os.fsync(stream.fileno())
        temporary.replace(path)
        with contextlib.suppress(OSError):
            directory_fd = os.open(path.parent, _DIR_FLAGS)
            try:
                os.fsync(directory_fd)
            finally:
                os.close(directory_fd)
    except BaseException:
        temporary.unlink(missing_ok=True)
        raise
