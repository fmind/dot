---
name: cli
description: "Build Go CLIs and unified server/MCP entrypoints with urfave/cli/v3, env sources, exit contracts, and optional Charm v2 TUIs."
---

# Go CLIs & Unified Entrypoints

Use `github.com/urfave/cli/v3` as the single entrypoint layer for CLIs, HTTP API servers, web UI servers, and MCP servers so flags, environment variables, `--help`, `--version`, and signal cancellation stay uniform with zero runtime transitive dependencies.

Follow [engineering/cli-contracts](../../../engineering/references/cli-contracts.md) for the shared help, stream, exit-code, color, JSON, secret, and safety contract.

## Defaults

### Surface unification

- **Zero-dep entrypoint**: Prefer `github.com/urfave/cli/v3` with `Sources: cli.EnvVars(...)` for flags and env settings (`cli.NewValueSourceChain` when layering files) instead of mixing `flag` and `caarlos0/env/v11`.
- **Opt-in `caarlos0/env/v11`**: Use `caarlos0/env/v11` only when a library or worker loads a large environment-only struct with no CLI flags.
- **Exception for ADK agents**: `google.golang.org/adk/v2` owns its own CLI via `full.NewLauncher()`, so keep ADK launchers separate from `urfave/cli/v3`.
- **Exception for zero-dependency libraries**: When a zero-runtime-dependency library ships a thin companion `cmd/<slug>`, use stdlib `flag` so downstream `go.mod` graphs stay dependency-free.
- **Thin `cmd/<slug>/main.go`**: Keep domain logic in the root package (or `internal/`) and copy [main.go.template](templates/main.go.template) and [main_test.go.template](templates/main_test.go.template) into `cmd/<slug>/`.

### CLI contracts and output

- **Streams, exits, and in-process tests**: Write data to `c.Root().Writer` and diagnostics to `c.Root().ErrWriter` (`os.Stderr`), call `signal.Ignore(syscall.SIGPIPE)` in `main()`, set a no-op `ExitErrHandler` so `Run` never calls `os.Exit` directly, return `cli.Exit(err, 2)` from `OnUsageError`, and map `syscall.EPIPE` to `0`, `cli.ExitCoder` to its code, `context.Canceled` to `130` (`143` on `SIGTERM`), and other errors to `1`.
- **TTY and `NO_COLOR`**: Detect stdout and stderr TTY separately with `os.File.Stat()` (`fi.Mode()&os.ModeCharDevice != 0`), honoring `NO_COLOR`, `TERM=dumb`, and `--no-color`.
- **Machine-readable output**: Support `--json` using `encoding/json/v2` (`MarshalWrite`, adding `jsontext.WithIndent("  ")` on TTY and compact on pipes, plus trailing newline), keeping human summaries separate, emitting `error_code` on structured errors, and leaving stdout empty on pre-report failures.
- **Config, XDG, and tables**: Layer `cli.EnvVars` via `cli.NewValueSourceChain`, store user dirs via `os.UserConfigDir()` and `os.UserCacheDir()`, render zero-dep tables via `text/tabwriter`, and support `--dry-run`, `--yes`, and `--no-input` on destructive or interactive commands.
- **Injected version**: Declare `var version = "0.1.0"` in `main` for GoReleaser `-ldflags "-X main.version={{.Version}}"`, falling back to `debug.ReadBuildInfo()` when unstamped so `go install` and `go tool` report tagged versions automatically.
- **Shell completions**: Set `EnableShellCompletion: true` on the root `cli.Command` so `urfave/cli/v3` exposes built-in Fish, Bash, and Zsh completions without extra code.
- **Interactive TUIs (opt-in)**: Import Charm v2 modules from `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, and `charm.land/bubbles/v2` (not legacy `github.com/charmbracelet/*`).

## Workflow

### 1. Add `urfave/cli/v3`

```bash
go get github.com/urfave/cli/v3@latest
```

### 2. Wire signals and test the real binary

- Wrap `context.Background()` with `signal.NotifyContext(..., os.Interrupt, syscall.SIGTERM)` (or capture the signal directly to exit with `128 + int(sig)`, returning `130` for `SIGINT` and `143` for `SIGTERM`).
- Test `cmd.Run` directly for fast unit cases, and compile the binary into `t.TempDir()` in `package main_test` to prove `--version`, `--help`, env overrides, and unknown-flag exits.

## Documentation

- [urfave/cli v3](https://cli.urfave.org/v3/)
- [Bubble Tea v2](https://github.com/charmbracelet/bubbletea)
- Companion guides: [engineering/cli-contracts](../../../engineering/references/cli-contracts.md), [foundation](../foundation/GUIDE.md), [http-api](../http-api/GUIDE.md), [release](../release/GUIDE.md), [testing](../testing/GUIDE.md).
