---
name: cli
description: "Build Go CLIs and entrypoints with urfave/cli/v3, env sources, exits, and JSON output."
---

# Go CLIs & Unified Entrypoints

Use `github.com/urfave/cli/v3` as one zero-dep entrypoint for CLIs, servers, and MCP tools (or stdlib `flag` for tiny zero-dep library/worker binaries).

Follow [engineering/cli-contracts](../../engineering/references/cli-contracts.md) for shared help, stream, exit-code, color, JSON, secret, and safety rules.

## Defaults

### Surface and entrypoints

- **Thin `cmd/<slug>/main.go`**: Keep domain logic in the root package or `internal/`, limiting `main.go` to flag parsing, wiring, and exit mapping.
- **Multi-surface UAI adapters**: Use [uai](../../uai/SKILL.md) (`surfaces.Main`) instead of hand-wiring `urfave/cli/v3` when projecting CLI, MCP, HTTP, and Skill surfaces together.
- **Env sources**: Use `Sources: cli.EnvVars(...)` (or `cli.NewValueSourceChain` with config files) instead of separate env libraries.
- **ADK exception**: Keep `google.golang.org/adk/v2` launchers (`full.NewLauncher()`) separate from `urfave/cli/v3`.

### Go and `urfave/cli/v3` traps

- **Streams and `SIGPIPE`**: Write data to `c.Root().Writer`, diagnostics to `c.Root().ErrWriter`, and handle `syscall.SIGPIPE` via `signal.Notify` in `main()`.
- **No-op `ExitErrHandler`**: Override default `ExitErrHandler` because it calls `os.Exit` and skips defers.
- **Custom exit mapping**: Keep exit handling in `main()` so custom `EPIPE`, signal (`130`/`143`), and JSON exit mapping run cleanly.
- **Subcommand flag inheritance**: `urfave/cli/v3` inherits root flags (`Local: false`) and `OnUsageError` by default (set `OnUsageError` once on root without threading it into subcommands). When marking root flags `Local: true` to keep `completion` or `mcp` help clean, avoid re-declaring flags on nested subcommands that already inherit them from a parent, and remember `cmd.IsSet()` returns `true` for `cli.EnvVars` values (prepend a tiny `cli.ValueSource` probe in `cli.NewValueSourceChain` if you must distinguish CLI flags from env defaults instead of hand-rolling a shadow argv parser).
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

- Structure `cmd/<slug>/main.go` around a testable `run(args []string, stdout, stderr io.Writer) int` helper.
- Build the real binary into `t.TempDir()` in `package main_test` to prove `--version`, `--help`, env overrides, JSON errors, exit `2`, and `EPIPE` on a real output path (`--version`, data, or `--json`, not only `--help` which `urfave/cli/v3` renders directly).
