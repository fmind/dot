---
name: async
description: "Build asyncio/AnyIO concurrency with TaskGroup cancellation, loop_factory, bounded pools, and SIGTERM drain."
---

# Python Async

Use `asyncio` only for concurrent I/O waits, defaulting to stdlib unless building a backend-agnostic library or framework app that already pulls AnyIO.

### Concurrency fit

- **CPU-bound work**: Offload pure Python to `InterpreterPoolExecutor` or C extensions to `ProcessPoolExecutor`.
- **Blocking and sequential code**: Keep blocking drivers sync or behind `asyncio.to_thread`, and keep sequential CLIs or scripts synchronous.

## Runtime Invariants

### Cancellation and shutdown

- **Exit a `TaskGroup` early via `group.cancel()`**: Replaces sentinel exceptions in modern Python and AnyIO.
- **Worker threads**: Cancelling `asyncio.to_thread` never stops the thread, so pass a `threading.Event` stop flag and join within shutdown grace.
- **AnyIO shields**: `fail_after` and `move_on_after` use sync `with`, so shield cleanup via `with anyio.move_on_after(sec, shield=True):` before re-raising cancellation.
- **`SIGTERM` drain**: In long-running workers, flip an `asyncio.Event` on `SIGTERM` or `SIGINT`, stop claiming work, drain in-flight tasks under a bounded deadline, and isolate resource cleanup in `finally`.

### Loops, pools, and debugging

- **Bound pools and queues**: Use `Executor.map(fn, items, buffersize=n)` and fixed workers plus `asyncio.Queue(maxsize=...)` instead of semaphores over millions of tasks.
- **Use `loop_factory`**: Pass to `asyncio.run`, `asyncio.Runner` (`uvloop.run(main())`), and `pytest_asyncio_loop_factories` instead of deprecated `set_event_loop_policy` and `uvloop.install()`.
- **Close async generators deterministically**: Wrap async generators in `async with contextlib.aclosing(gen):` so `finally` cleanup runs on the live loop rather than during GC on a closed loop.
- **Retain background task refs**: Store detached `create_task` handles in a `set` with `task.add_done_callback(tasks.discard)` so GC cannot collect them mid-flight.
- **In-process hung-loop dump**: Register `SIGUSR1` calling `asyncio.print_call_graph(task, file=sys.stderr)` over `asyncio.all_tasks()` to avoid ptrace-blocked `python -m asyncio pstree <pid>` per [performance](performance.md).

## Documentation

- [Asyncio tasks](https://docs.python.org/3/library/asyncio-task.html)
- [AnyIO cancellation](https://anyio.readthedocs.io/en/stable/cancellation.html)
- [AnyIO threads](https://anyio.readthedocs.io/en/stable/threads.html)
- [CPython changelog](https://docs.python.org/3/whatsnew/changelog.html)
