---
name: async
description: "Build asyncio/AnyIO concurrency with TaskGroup cancellation, loop_factory, bounded pools, and SIGTERM drain."
---

# Python Async

Use `asyncio` only for concurrent I/O waits. Keep CPU work in `InterpreterPoolExecutor` (`3.14+`, pure Python) or `ProcessPoolExecutor` (C extensions), blocking drivers sync or behind `asyncio.to_thread`, and sequential CLIs/scripts synchronous. Default to stdlib `asyncio`, and use AnyIO only for backend-agnostic libraries or frameworks already pulling it.

## Version-Specific Invariants

- **Exit a `TaskGroup` early via `group.cancel()`** (`Python 3.15+` / `AnyIO 4.14+`) instead of sentinel exceptions.
- **Bound pools & queues**: use `Executor.map(fn, items, buffersize=n)` (`3.14+`) and fixed workers + `asyncio.Queue(maxsize=...)` instead of semaphores over millions of tasks.
- **Use `loop_factory`**: pass to `asyncio.run` / `asyncio.Runner` (`uvloop.run(main())`) and `pytest_asyncio_loop_factories` (`set_event_loop_policy` and `uvloop.install()` warn in `3.14+` and disappear in `3.16`).
- **Close async generators deterministically**: wrap async generators in `async with contextlib.aclosing(gen):` so `finally` cleanup runs on the live loop rather than at GC time on a closed loop.
- **In-process hung-loop dump**: register `SIGUSR1` calling `asyncio.print_call_graph(task, file=sys.stderr)` over `asyncio.all_tasks()` (`3.14+`), avoiding ptrace-blocked `python -m asyncio pstree <pid>` ([performance](performance.md)).
- **Worker threads, shields, & `SIGTERM` drain**: cancelling `asyncio.to_thread` never stops the thread. Pass a `threading.Event` stop flag and join within shutdown grace. In AnyIO, `fail_after`/`move_on_after` use sync `with` (shield cleanup via `with anyio.move_on_after(sec, shield=True):`, then re-raise cancellation). In long-running workers, flip an `asyncio.Event` on `SIGTERM`/`SIGINT`, stop claiming work, drain in-flight tasks under a bounded deadline, and isolate each resource's cleanup in `finally`.
- **Retain background task refs**: store detached `create_task` handles in a `set` (`task.add_done_callback(tasks.discard)`) so GC cannot collect them mid-flight.

## Documentation

- [Asyncio tasks](https://docs.python.org/3/library/asyncio-task.html) · [AnyIO cancellation](https://anyio.readthedocs.io/en/stable/cancellation.html) · [AnyIO threads](https://anyio.readthedocs.io/en/stable/threads.html) · [CPython changelog](https://docs.python.org/3/whatsnew/changelog.html)
