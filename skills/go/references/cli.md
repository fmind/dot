---
name: cli
description: "Build Go CLIs and entrypoints with urfave/cli/v3, env sources, exits, and JSON output."
---

# Go CLIs & Unified Entrypoints

Use `github.com/urfave/cli/v3` as one zero-dep entrypoint for CLIs, servers, and MCP tools (or stdlib `flag` for tiny zero-dep library/worker binaries).

Follow [engineering/cli-contracts](../../engineering/references/cli-contracts.md) for shared help, stream, exit-code, color, JSON, secret, and safety rules.

## Defaults

### Surface and entrypoints

- **Thin `cmd/<slug>/main.go`**: Keep domain logic in the root package or `internal/`, starting from [main.go.template](../templates/cli/main.go.template) and [main_test.go.template](../templates/cli/main_test.go.template).
- **Env sources**: Use `Sources: cli.EnvVars(...)` (or `cli.NewValueSourceChain` with config files) instead of separate env libraries.
- **ADK exception**: Keep `google.golang.org/adk/v2` launchers (`full.NewLauncher()`) separate from `urfave/cli/v3`.

### Go and `urfave/cli/v3` traps

- **Streams and `SIGPIPE`**: Write data to `c.Root().Writer`, diagnostics to `c.Root().ErrWriter`, and handle `syscall.SIGPIPE` via `signal.Notify` in `main()`.
- **No-op `ExitErrHandler`**: Override default `ExitErrHandler` because it calls `os.Exit` and skips defers.
- **Custom exit mapping**: Keep exit handling in `main()` so custom `EPIPE`, signal (`130`/`143`), and JSON exit mapping run cleanly.
- **Subcommand flag inheritance**: Root flags do not parse after a subcommand, and `OnUsageError` is not inherited.
- **Shared leaf flags**: Mirror shared flags on leaf commands and read them via `Lineage()`.
- **Keep `-v` free**: Set `HideVersion: true` with a `Local: true` `--version` (`-V`) flag on the root command.
- **TTY detection**: Detect stdout and stderr TTYs separately via `golang.org/x/term.IsTerminal` (never `os.ModeCharDevice`, true on `/dev/null`).
- **TTY anti-spoofing**: Sanitize control/bidi runes before writing untrusted text to a TTY.
- **Signal restore**: Call `signal.Stop(sigCh)` on the first `SIGINT`/`SIGTERM` so a second signal exits immediately.
- **Version injection**: Keep `var version string` separate from the dev fallback for `-X main.version={{.Version}}`.
- **Shell completions**: Set `EnableShellCompletion: true` on CLI root commands (omit on servers, workers, and MCP stdio binaries).

## Workflow

### 1. Install CLI packages

```bash
go get github.com/urfave/cli/v3 golang.org/x/term
```

### 2. Wire and test the CLI

- Start from [main.go.template](../templates/cli/main.go.template) and [main_test.go.template](../templates/cli/main_test.go.template).
- Build the real binary into `t.TempDir()` in `package main_test` to prove `--version`, `--help`, env overrides, JSON errors, `EPIPE`, and exit `2`.
