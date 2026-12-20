"""Subprocess execution for CLI integrations: timeouts, cancellation, redaction, and process-group cleanup."""

from __future__ import annotations

import os
import re
import selectors
import shutil
import signal
import subprocess
import sys
import threading
import time
from collections.abc import Callable, Generator, Mapping, Sequence
from concurrent.futures import ThreadPoolExecutor
from contextlib import ExitStack, contextmanager, nullcontext, suppress
from dataclasses import dataclass
from pathlib import Path
from typing import IO, Any

from fmind_dot.errors import CommandTimeoutError, DotError, sigterm_as_keyboard_interrupt
from fmind_dot.reporting import is_tty

__all__ = [
    "CommandResult",
    "Runner",
    "deferred_launch_interrupts",
    "diagnostic_line",
    "run_parallel",
    "sigterm_as_keyboard_interrupt",
    "terminate_process",
]

_TERMINATION_GRACE_SECONDS = 2.0
_CREDENTIAL_URL = re.compile(r"(?i)\b([a-z][a-z0-9+.-]*://)[^/\s@]+@")
_PREFIXED_TOKEN = re.compile(
    r"(?:\b(?:gh[opsur]_|github_pat_|glpat-|sk-|xai-|pypi-|hf_|npm_)[A-Za-z0-9_+/=-]{20,}"
    r"|\bxox[abprs]-[A-Za-z0-9_+/=-]{10,}|\bAIza[A-Za-z0-9_+/=-]{35,}|\bya29\.[A-Za-z0-9._-]{20,}"
    r"|(?<![A-Za-z0-9])1//0[A-Za-z0-9_+/=-]{20,}|\b(?:AKIA|ASIA)[0-9A-Z]{16}\b"
    r"|\beyJ[A-Za-z0-9_-]{10,}\.eyJ[A-Za-z0-9_-]{10,}\.[A-Za-z0-9_-]+)"
)
_OPAQUE_TOKEN = re.compile(
    rf"{_PREFIXED_TOKEN.pattern}"
    r"|(?<![A-Za-z0-9_+/=-])(?![0-9a-f]{40}\b)(?![A-Z][A-Z0-9]*_[A-Z0-9_]*\b)"
    r"(?=[A-Za-z0-9_+/=-]*[A-Za-z])(?=[A-Za-z0-9_+/=-]*[0-9+/=])[A-Za-z0-9_+/=-]{32,}"
)
_PATH = re.compile(r"(?<![^\s'\"(=])[~/][^\s'\"]*")
_TOKEN_SEGMENT = re.compile(
    r"(?<![^/])(?=[A-Za-z0-9_+=-]*[A-Z])(?=[A-Za-z0-9_+=-]*[a-z])(?=[A-Za-z0-9_+=-]*[0-9])"
    r"[A-Za-z0-9_+=-]{20,}(?=/|[:.,;)]*$)"
)


@dataclass(frozen=True)
class CommandResult:
    """Captured output and exit code from a completed subprocess."""

    stdout: str
    stderr: str
    returncode: int


def _redact(text: str) -> str:
    redacted, position = [], 0
    for path in _PATH.finditer(text):
        redacted += [
            _OPAQUE_TOKEN.sub("<redacted>", text[position : path.start()]),
            _TOKEN_SEGMENT.sub("<redacted>", _PREFIXED_TOKEN.sub("<redacted>", path.group())),
        ]
        position = path.end()
    return "".join([*redacted, _OPAQUE_TOKEN.sub("<redacted>", text[position:])])


def diagnostic_line(text: str, limit: int = 160) -> str:
    """Return the first non-empty output line without credentials, control characters, or excess length."""
    line = "".join(c for c in next((i.strip() for i in text.splitlines() if i.strip()), "") if c.isprintable())
    redacted = _redact(_CREDENTIAL_URL.sub(r"\1<redacted>@", line))
    return redacted if len(redacted) <= limit else redacted[: limit - 1].rstrip() + "…"


@contextmanager
def deferred_launch_interrupts() -> Generator[None]:
    """Defer SIGINT/SIGTERM while launching and recording a child process so cleanup cannot be skipped."""
    if threading.current_thread() is not threading.main_thread():
        yield
        return
    pending: list[int] = []
    try:
        with ExitStack() as restore:
            for sig in (signal.SIGINT, signal.SIGTERM):
                if callable(prev := signal.getsignal(sig)):
                    restore.callback(signal.signal, sig, prev)
                    signal.signal(sig, lambda s, _f: pending.append(s))
            yield
    finally:
        for sig in pending:
            signal.raise_signal(sig)


@contextmanager
def _deferred_interrupts() -> Generator[list[bool]]:
    interrupted = [False]
    if threading.current_thread() is not threading.main_thread():
        yield interrupted
        return

    def _mark_interrupted(_signum: int, _frame: object) -> None:
        interrupted[0] = True

    prev = signal.signal(signal.SIGINT, _mark_interrupted)
    try:
        yield interrupted
    finally:
        signal.signal(signal.SIGINT, prev)


def signal_process(process: subprocess.Popen[Any], signum: signal.Signals, *, group: bool = True) -> None:
    """Deliver a signal to a child process group (or single process), ignoring gone or EPERM targets."""
    if group:
        try:
            os.killpg(process.pid, signum)
        except ProcessLookupError:
            pass
        except PermissionError:
            return
        else:
            return
    with suppress(ProcessLookupError, PermissionError):
        process.send_signal(signum)


def _wait_process_group(pid: int, deadline: float) -> bool:
    """Return True if any process in the PGID is still alive when the grace deadline expires."""
    while True:
        try:
            os.killpg(pid, 0)
        except ProcessLookupError, PermissionError:
            return False
        remaining = deadline - time.monotonic()
        if remaining <= 0:
            return True
        time.sleep(min(0.05, remaining))


def _close_process_streams(process: subprocess.Popen[Any]) -> None:
    for stream in (process.stdin, process.stdout, process.stderr):
        if stream is not None:
            with suppress(OSError):
                stream.close()


def terminate_process(process: subprocess.Popen[Any], *, group: bool = True, close_streams: bool = True) -> None:
    """Terminate a process (or its process group) with SIGTERM grace before SIGKILL and reap it."""
    timed_out, group_alive = False, group
    deadline = time.monotonic() + _TERMINATION_GRACE_SECONDS
    try:
        if process.returncode is None or group:
            signal_process(process, signal.SIGTERM, group=group)
        if process.returncode is None:
            try:
                process.wait(timeout=_TERMINATION_GRACE_SECONDS)
            except subprocess.TimeoutExpired:
                timed_out = True
        if group and not timed_out:
            group_alive = _wait_process_group(process.pid, deadline)
    finally:
        if timed_out or process.returncode is None or (group and group_alive):
            signal_process(process, signal.SIGKILL, group=group)
        if close_streams:
            _close_process_streams(process)
        if process.returncode is None:
            try:
                process.wait(timeout=3)
            except subprocess.TimeoutExpired:
                with suppress(ProcessLookupError, PermissionError):
                    process.kill()


def _drain_prefix(
    process: subprocess.Popen[bytes],
    args: Sequence[str],
    *,
    limit: int,
    deadline: float | None,
    timeout: float | None,
) -> tuple[bytes, int, str]:
    assert process.stdout is not None  # noqa: S101
    assert process.stderr is not None  # noqa: S101
    head, err = bytearray(), bytearray()
    with selectors.DefaultSelector() as sel:
        sel.register(process.stdout, selectors.EVENT_READ, data="out")
        sel.register(process.stderr, selectors.EVENT_READ, data="err")
        while sel.get_map():
            wait_for = None if deadline is None else deadline - time.monotonic()
            if wait_for is not None and wait_for <= 0:
                raise subprocess.TimeoutExpired(list(args), timeout or 0)
            events = sel.select(timeout=wait_for)
            if not events:
                raise subprocess.TimeoutExpired(list(args), timeout or 0)
            for key, _mask in events:
                fd = key.fileobj if isinstance(key.fileobj, int) else key.fileobj.fileno()
                size = min(65536, limit - len(head)) if key.data == "out" else 65536
                chunk = os.read(fd, size)
                if not chunk:
                    sel.unregister(key.fileobj)
                elif key.data == "out":
                    head.extend(chunk)
                    if len(head) >= limit:
                        return bytes(head), 0, ""
                elif len(err) < 65536:
                    err.extend(chunk[: 65536 - len(err)])
    wait_for = None if deadline is None else max(0.0, deadline - time.monotonic())
    return bytes(head), process.wait(timeout=wait_for), err.decode("utf-8", errors="replace")


class Runner:
    """Run external tools with timeout and process-group cleanup."""

    requires_tty: bool = True

    def __init__(self) -> None:
        self._cancelled = threading.Event()
        self._process_lock = threading.Lock()
        self._process_done = threading.Condition(self._process_lock)
        self._processes: set[subprocess.Popen[Any]] = set()

    def cancel(self) -> None:
        """Mark the runner cancelled and terminate all active child process groups."""
        self._cancelled.set()
        with self._process_done:
            processes = [proc for proc in self._processes if proc.returncode is None]
        alive = processes
        try:
            for proc in processes:
                signal_process(proc, signal.SIGTERM)
            deadline = time.monotonic() + _TERMINATION_GRACE_SECONDS
            with self._process_done:
                while True:
                    alive = [proc for proc in processes if proc in self._processes and proc.returncode is None]
                    remaining = deadline - time.monotonic()
                    if not alive or remaining <= 0:
                        break
                    self._process_done.wait(timeout=remaining)
        finally:
            with self._process_done:
                remaining_alive = [proc for proc in alive if proc in self._processes and proc.returncode is None]
            for proc in remaining_alive:
                signal_process(proc, signal.SIGKILL)

    def which(self, command: str) -> Path | None:
        """Resolve an executable on PATH, or return None if missing."""
        return Path(resolved) if (resolved := shutil.which(command)) else None

    def run(
        self,
        args: Sequence[str],
        *,
        cwd: Path | None = None,
        input_text: str | None = None,
        env: Mapping[str, str] | None = None,
        timeout: float | None = None,
        check: bool = True,
    ) -> CommandResult:
        """Run one argv-only subprocess in its own process group with bounded cleanup."""
        if not args:
            raise DotError("cannot run an empty command")
        if self._cancelled.is_set():
            raise DotError("operation cancelled")
        process: subprocess.Popen[str] | None = None
        try:
            with deferred_launch_interrupts():
                # Central argv-only subprocess wrapper (shell=False) for caller-built command lists.
                process = subprocess.Popen(  # nosemgrep: dangerous-subprocess-use-audit
                    list(args),
                    cwd=cwd,
                    env={**os.environ, **env} if env else None,
                    stdin=subprocess.PIPE if input_text is not None else subprocess.DEVNULL,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    start_new_session=True,
                    encoding="utf-8",
                    errors="replace",
                )
                with self._process_lock:
                    self._processes.add(process)
            if self._cancelled.is_set():
                raise DotError("operation cancelled")
            stdout, stderr = process.communicate(input_text, timeout=timeout)
        except subprocess.TimeoutExpired as error:
            if process is not None:
                terminate_process(process)
            raise CommandTimeoutError(f"command timed out: {args[0]}") from error
        except BaseException:
            if process is not None:
                terminate_process(process)
            raise
        finally:
            if process is not None:
                with self._process_done:
                    self._processes.discard(process)
                    self._process_done.notify_all()
        if check and process.returncode != 0:
            raise DotError(f"command failed ({process.returncode}): {args[0]}")
        return CommandResult(stdout=stdout, stderr=stderr, returncode=process.returncode)

    def read_prefix(
        self,
        args: Sequence[str],
        *,
        limit: int,
        cwd: Path | None = None,
        env: Mapping[str, str] | None = None,
        timeout: float | None = None,
    ) -> tuple[bytes, int, str]:
        """Read up to limit stdout bytes from an argv-only subprocess with bounded cleanup."""
        if not args:
            raise DotError("cannot run an empty command")
        if self._cancelled.is_set():
            raise DotError("operation cancelled")
        deadline = None if timeout is None else time.monotonic() + timeout
        process: subprocess.Popen[bytes] | None = None
        try:
            with deferred_launch_interrupts():
                process = subprocess.Popen(  # nosemgrep: dangerous-subprocess-use-audit
                    list(args),
                    cwd=cwd,
                    env={**os.environ, **env} if env else None,
                    stdin=subprocess.DEVNULL,
                    stdout=subprocess.PIPE,
                    stderr=subprocess.PIPE,
                    start_new_session=True,
                )
                with self._process_lock:
                    self._processes.add(process)
            if self._cancelled.is_set():
                raise DotError("operation cancelled")
            return _drain_prefix(process, args, limit=limit, deadline=deadline, timeout=timeout)
        except subprocess.TimeoutExpired as error:
            raise CommandTimeoutError(f"command timed out: {args[0]}") from error
        finally:
            if process is not None:
                if process.returncode is None:
                    terminate_process(process)
                else:
                    _close_process_streams(process)
                with self._process_done:
                    self._processes.discard(process)
                    self._process_done.notify_all()

    def interactive(
        self,
        args: Sequence[str],
        *,
        cwd: Path | None = None,
        stdin: IO[str] | None = None,
        stdout: IO[str] | None = None,
        stderr: IO[str] | None = None,
        env: Mapping[str, str] | None = None,
    ) -> int:
        """Run an interactive subprocess attached to the caller streams and return its exit code."""
        if not args:
            raise DotError("cannot run an empty command")
        detached = not any(
            is_tty(stream if stream is not None else default)
            for stream, default in ((stdin, sys.stdin), (stdout, sys.stdout), (stderr, sys.stderr))
        )
        for stream in (stdout if stdout is not None else sys.stdout, stderr if stderr is not None else sys.stderr):
            with suppress(AttributeError, OSError, ValueError):
                stream.flush()
        with nullcontext([False]) if detached else _deferred_interrupts() as interrupted:
            process: subprocess.Popen[str] | None = None
            try:
                with deferred_launch_interrupts():
                    # Argv-only interactive wrapper (shell=False) for caller-built command lists.
                    process = subprocess.Popen(  # nosemgrep: dangerous-subprocess-use-audit
                        list(args),
                        cwd=cwd,
                        env={**os.environ, **env} if env else None,
                        stdin=stdin,
                        stdout=stdout,
                        stderr=stderr,
                        text=True,
                        encoding="utf-8",
                        errors="replace",
                        process_group=0 if detached else None,
                    )
                code = process.wait()
            except BaseException:
                if process is not None:
                    terminate_process(process, group=detached)
                raise
            if code == -signal.SIGINT or (interrupted[0] and code == 130):
                raise KeyboardInterrupt
            return code


def run_parallel[T, R](runner: Runner, function: Callable[[T], R], items: Sequence[T], workers: int) -> list[R]:
    """Execute a callable over items in bounded worker threads, cancelling runner on interrupts."""
    if workers < 1:
        raise ValueError("workers must be at least 1")
    executor = ThreadPoolExecutor(max_workers=min(workers, len(items))) if len(items) > 1 else None
    try:
        return list(executor.map(function, items)) if executor else ([function(items[0])] if items else [])
    except BaseException as error:
        if not isinstance(error, Exception):
            runner.cancel()
        raise
    finally:
        if executor is not None:
            executor.shutdown(wait=True, cancel_futures=True)
