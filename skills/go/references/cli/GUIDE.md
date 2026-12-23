---
name: cli
description: "Build Go CLIs and unified server/MCP entrypoints with urfave/cli/v3, env sources, exit contracts, and optional Charm v2 TUIs."
---

# Go CLIs & Unified Entrypoints

Use `github.com/urfave/cli/v3` as the single entrypoint layer for CLIs, servers, and MCP tools so flags, env vars, help, version, and signals stay uniform with zero runtime transitive deps.

Follow [engineering/cli-contracts](../../../engineering/references/cli-contracts.md) for the shared help, stream, exit-code, color, JSON, secret, and safety contract.

## Defaults

### Surface unification

- **Zero-dep entrypoint**: Prefer `github.com/urfave/cli/v3` with `Sources: cli.EnvVars(...)` instead of mixing `flag` and `caarlos0/env/v11`.
- **Opt-in `caarlos0/env/v11`**: Use it only when a library or worker loads a large env-only struct with no CLI flags.
- **ADK agent exception**: Keep `google.golang.org/adk/v2` launchers (`full.NewLauncher()`) separate from `urfave/cli/v3`.
- **Zero-dep library exception**: Use stdlib `flag` in a companion `cmd/<slug>` so downstream `go.mod` graphs stay dependency-free.
- **Thin `cmd/<slug>/main.go`**: Keep domain logic in the root package or `internal/`, and copy [main.go.template](templates/main.go.template) and [main_test.go.template](templates/main_test.go.template).

### Streams, exits, and JSON

- **Streams and `SIGPIPE`**: Write data to `c.Root().Writer`, diagnostics to `c.Root().ErrWriter`, and call `signal.Ignore(syscall.SIGPIPE)` in `main()`.
- **Exit mapping**: Set a no-op `ExitErrHandler`, return `cli.Exit(err, 2)` from `OnUsageError`, and map `EPIPE` to `0`, `ExitCoder` to its code, `SIGINT` to `130`, `SIGTERM` to `143`, and other errors to `1`.
- **TTY and `NO_COLOR`**: Check stdout and stderr TTY separately via `os.File.Stat()`, honoring `NO_COLOR`, `TERM=dumb`, and `--no-color`.
- **TTY anti-spoofing sanitization**: Escape ANSI/ESC, C0/C1, DEL, bare CR, and Unicode bidi/line-separator runes on untrusted paths, diffs, and API text before writing to a TTY.
- **Machine-readable `--json`**: Encode with `encoding/json/v2` (`MarshalWrite`, indented on TTY, compact on pipes, trailing newline), emit `error_code` on errors, and keep stdout empty on pre-report failures.

### Config, completions, and TUIs

- **Config layering and paths**: Chain `cli.EnvVars` via `cli.NewValueSourceChain`, store dirs via `os.UserConfigDir()` and `os.UserCacheDir()`, render tables via `text/tabwriter`, and offer `--dry-run`, `--yes`, and `--no-input` on destructive or interactive verbs.
- **Injected version**: Keep `const fallbackVersion = "dev"` separate from unstamped `var version string` for GoReleaser `-ldflags "-X main.version={{.Version}}"`, falling back to `debug.ReadBuildInfo()` then `fallbackVersion`.
- **Restore default signal handling**: Call `signal.Stop(sigCh)` immediately on receiving the first `SIGINT` or `SIGTERM` so a second interrupt exits at once instead of blocking.
- **Shell completions**: Set `EnableShellCompletion: true` on the root `cli.Command` for built-in Fish, Bash, and Zsh completions.
- **Interactive TUIs (opt-in)**: Import Charm v2 from `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, and `charm.land/bubbles/v2` rather than legacy `github.com/charmbracelet/*`.

## Workflow

### 1. Add `urfave/cli/v3`

```bash
go get github.com/urfave/cli/v3@<version>
```

### 2. Wire signals and test the real binary

- Wrap `context.Background()` with `signal.NotifyContext(..., os.Interrupt, syscall.SIGTERM)` to handle graceful shutdown and signal exit codes.
- Unit-test `cmd.Run` directly, and build the binary into `t.TempDir()` in `package main_test` to prove `--version`, `--help`, env overrides, and unknown-flag exits.

## Documentation

- [urfave/cli v3](https://cli.urfave.org/v3/)
- [Bubble Tea v2](https://github.com/charmbracelet/bubbletea)
- [engineering/cli-contracts](../../../engineering/references/cli-contracts.md)
- [foundation](../foundation/GUIDE.md)
- [http-api](../http-api/GUIDE.md)
- [release](../release/GUIDE.md)
- [testing](../testing/GUIDE.md)
