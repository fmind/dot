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
- **Explicit `os.LookupEnv` loader**: Prefer stdlib env loading for env-only services, keeping `caarlos0/env/v11` opt-in for huge tag-driven structs.
- **ADK agent exception**: Keep `google.golang.org/adk/v2` launchers (`full.NewLauncher()`) separate from `urfave/cli/v3`.
- **Zero-dep library exception**: Use stdlib `flag` in a companion `cmd/<slug>` so downstream `go.mod` graphs stay dependency-free.
- **Thin `cmd/<slug>/main.go`**: Keep domain logic in the root package or `internal/`, copying [main.go.template](templates/main.go.template) and [main_test.go.template](templates/main_test.go.template).

### Streams, exits, and JSON

- **Streams and `SIGPIPE`**: Write data to `c.Root().Writer`, diagnostics to `c.Root().ErrWriter`, and call `signal.Notify(make(chan os.Signal, 1), syscall.SIGPIPE)` in `main()`.
- **Exit mapping**: Set a no-op `ExitErrHandler`, return `cli.Exit(err, 2)` from `OnUsageError`, and map `EPIPE` to `0`, `SIGINT` to `130`, `SIGTERM` to `143`, and other errors to `1`.
- **TTY and `NO_COLOR`**: Check stdout and stderr TTY separately via `os.File.Stat()`, stripping decoration on non-TTY streams without switching text output to JSON.
- **Color flags and env**: Honor `--color=auto|always|never` validated via `Validator` for exit `2`, alongside `--no-color`, `NO_COLOR`, `FORCE_COLOR` or `CLICOLOR_FORCE`, `CLICOLOR=0`, and `TERM=dumb`.
- **TTY anti-spoofing**: Escape ANSI/ESC, C0/C1, DEL, bare CR, and Unicode bidi/line-separator runes on untrusted text before writing to a TTY.
- **Machine-readable `--json`**: Encode with `encoding/json/v2` (indented on interactive TTYs, compact on pipes and `TERM=dumb`), and keep stdout empty on pre-report failures.
- **JSON error envelope**: Emit a structured JSON error envelope (`error_code`, `message`, optional `hint`) on stderr when `--json` is active.
- **Timeouts**: Map `context.DeadlineExceeded` to `error_code` `timeout` alongside `cli.DurationFlag` `--timeout` and `context.WithTimeout` for network or subprocess CLIs.

### Config, version, and completions

- **Config layering and paths**: Chain `cli.EnvVars` via `cli.NewValueSourceChain`, store dirs via `os.UserConfigDir()` and `os.UserCacheDir()`, and render tables via `text/tabwriter`.
- **Injected version**: Keep `const fallbackVersion = "dev"` separate from unstamped `var version string` for `-ldflags "-X main.version={{.Version}}"`, falling back to `debug.ReadBuildInfo()`.
- **Restore default signals**: Call `signal.Stop(sigCh)` immediately on the first `SIGINT` or `SIGTERM` so a second interrupt exits at once.
- **Shell completions**: Set `EnableShellCompletion: true` on the root `cli.Command` for built-in Fish, Bash, and Zsh completions.

### Interactive TUIs (opt-in)

- **Charm v2 imports**: Import `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, and `charm.land/bubbles/v2` rather than `github.com/charmbracelet/*`.
- **Isolated templates**: Copy [tui.go.template](templates/tui.go.template) and [tui_test.go.template](templates/tui_test.go.template) into `internal/tui/` so root libraries stay zero-dep.
- **Signal and TTY ownership**: Guard `tui.Run` behind a TTY check, pass `tea.WithContext` and `tea.WithoutSignalHandler()`, and map `tea.ErrProgramKilled` to `130` or `143`.
- **Colors and `NO_COLOR`**: Adapt via `tea.RequestBackgroundColor` and `lipgloss.LightDark`, forcing `colorprofile.ASCII` whenever `NO_COLOR` is non-empty.

## Workflow

### 1. Add `urfave/cli/v3`

```bash
go get github.com/urfave/cli/v3@<version>
```

### 2. Wire signals and test the real binary

- Use `signalContext()` (`context.WithCancelCause`, `signal.Notify`, and immediate `signal.Stop`) as in [main.go.template](templates/main.go.template) for distinct `130` and `143` exits.
- Reserve `signal.NotifyContext` for servers that exit `0` on graceful drain.
- Unit-test `cmd.Run` directly and build the binary into `t.TempDir()` in `package main_test` to prove `--version`, `--help`, env overrides, and exit `2`.

## Documentation

- [urfave/cli v3](https://cli.urfave.org/v3/)
- [Bubble Tea v2](https://github.com/charmbracelet/bubbletea)
- [engineering/cli-contracts](../../../engineering/references/cli-contracts.md)
- [foundation](../foundation/GUIDE.md)
- [http-api](../http-api/GUIDE.md)
- [release](../release/GUIDE.md)
- [testing](../testing/GUIDE.md)
