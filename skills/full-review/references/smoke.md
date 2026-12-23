---
name: smoke
description: "Smoke-test every repo task and CLI command, treating warnings as failures."
---

# Smoke

Exercise every exposed repo task and CLI entry point, reporting a pass/fail/skip matrix (runs in [full-review](../SKILL.md) `report` mode unless fixes are requested).

## Workflow

### 1. Discover every exposed entry point

- Inspect all mise tasks ([task conventions](../../mise/references/task-conventions.md#offline-checks-hooks-and-naming) covers `quiet = true`), Go `cmd/*` entry points or Python `[project.scripts]`, and `README.md` or CI commands before running.

```bash
mise tasks ls --no-global --json --hidden | jq -r '.[] | [.name, ((.depends // []) | map(if type == "string" then . else (.task // tostring) end) | join(",")), ((.run // []) | map(if type == "string" then . else (.task // tostring) end) | join(" && "))] | @tsv'
```

### 2. Gate side effects

- Run external tasks (deploy, release, publish, push, upgrade, login, prune) only with approval and `--dry-run`, otherwise mark them skipped with a reason.
- Run mutating tasks (format, fix, lock, generate) [in an isolated snapshot](../../git-delivery/references/git-worktree.md).
- Probe service tasks (serve, dev, watch) under a short timeout with `xh` or project-pinned `hurl --test` ([http-probing](http-probing.md)) and kill only processes you spawned.

### 3. Run tasks with closed stdin and scan warnings

- Run the aggregate gate first, then each isolated task with closed stdin, a timeout, and temp report and log files cleaned on `EXIT`.
- Scan logs even on exit `0` for `warning`, `deprecated`, `deprecation`, `DATA RACE`, `FAIL`, `SKIP`, `Traceback`, pytest warning summaries, and skipped tests.

```bash
report="$(mktemp)" && log="$(mktemp)" && trap 'rm -f "$report" "$log"' EXIT
mise run --force --timeout 10m --report-file "$report" <task> </dev/null >"$log" 2>&1; echo "exit=$?"
```

### 4. Walk CLIs and report the matrix

- Test `--help` across subcommands, run read-only commands, validate `--json` with jq, and confirm bad args exit non-zero cleanly without tracebacks.
- Report a matrix of entry point, exit code, warnings, and status (`passed`, `failed`, or `skipped` with reason, noting `skipped != passed`).

### 5. Diagnose stuck ports and processes

- Use `witr` with `--json` to trace a port, process, container, or file back to what started it instead of chaining `ps`, `lsof`, and `docker ps`.
- Treat exit code `1` as found with warnings rather than failure (`0` clean, `2` not found, `3` permission denied, `4` ambiguous or bad input, `5` internal error, `6` cause unknown).

```bash
witr --port 8080 --json
witr <name> --json
witr --pid <pid> --tree
witr --container <name-or-id> --json
witr all --listening --json
```

## Documentation

- [witr](https://github.com/pranshuparmar/witr)
- [http-probing](http-probing.md)
