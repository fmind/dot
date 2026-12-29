---
name: cli
description: "Build Go CLIs and unified server/MCP entrypoints with urfave/cli/v3, env sources, exit contracts, and optional Charm v2 TUIs."
---

# Go CLIs & Unified Entrypoints

Use `github.com/urfave/cli/v3` as one entrypoint for CLIs, servers, and MCP tools with zero transitive deps.

Follow [engineering/cli-contracts](../../../engineering/references/cli-contracts.md) for shared help, stream, exit-code, color, JSON, secret, and safety rules.

## Defaults

### Surface unification

- **Zero-dep entrypoint**: Prefer `urfave/cli/v3` with `Sources: cli.EnvVars(...)` instead of mixing `flag` and `caarlos0/env/v11`.
- **Env-only and library exceptions**: Use `os.LookupEnv` for env-only services (keeping `caarlos0/env/v11` opt-in), `flag` for zero-dep library `cmd/<slug>`.
- **ADK agent exception**: Keep `google.golang.org/adk/v2` launchers (`full.NewLauncher()`) separate from `urfave/cli/v3`.
- **Thin `cmd/<slug>/main.go`**: Keep domain logic in the root package or `internal/`, copying [main.go.template](templates/main.go.template) and [main_test.go.template](templates/main_test.go.template).

### Streams, exits, and JSON

- **Streams and `SIGPIPE`**: Write data to `c.Root().Writer`, diagnostics to `c.Root().ErrWriter`, and handle `syscall.SIGPIPE` via `signal.Notify` in `main()`.
- **No-op `ExitErrHandler`**: Override default `ExitErrHandler` because it calls `os.Exit`, skipping defers and custom `EPIPE`, signal, and JSON exit mapping.
- **Exit mapping**: Return `cli.Exit(err, 2)` from `OnUsageError`, mapping `EPIPE` to `0`, `SIGINT` to `130`, `SIGTERM` to `143`, and other errors to `1`.
- **TTY and color**: Detect stdout and stderr TTYs separately, honoring `--color`, `NO_COLOR`, and `TERM=dumb`.
- **TTY anti-spoofing**: Escape ANSI/ESC, C0/C1, DEL, bare CR, and Unicode bidi runes on untrusted text before writing to a TTY.
- **Machine `--json` and timeouts**: Encode via `encoding/json/v2` (pretty on TTY, compact on pipes), map timeouts to `timeout`, and emit JSON errors to stderr.

### Config, version, and completions

- **Config and dirs**: Chain `cli.EnvVars` via `cli.NewValueSourceChain`, storing dirs under `os.UserConfigDir` and `os.UserCacheDir`.
- **Restore default signals**: Call `signal.Stop(sigCh)` on the first `SIGINT` or `SIGTERM` so a second interrupt exits immediately.
- **Injected version**: Keep `fallbackVersion = "dev"` separate from `var version string` for `-X main.version={{.Version}}`, with `debug.ReadBuildInfo()` fallback.
- **Shell completions**: Set `EnableShellCompletion: true` on the root `cli.Command` for built-in Fish, Bash, and Zsh completions.

### Interactive TUIs (opt-in)

- **Charm v2 imports**: Import `charm.land/bubbletea/v2`, `charm.land/lipgloss/v2`, and `charm.land/bubbles/v2` rather than `github.com/charmbracelet/*`.
- **Isolated templates**: Copy [tui.go.template](templates/tui.go.template) and [tui_test.go.template](templates/tui_test.go.template) into `internal/tui/` so root libraries stay zero-dep.
- **Signal and TTY ownership**: Guard `tui.Run` with a TTY check, pass `tea.WithContext` and `tea.WithoutSignalHandler()`, mapping `tea.ErrProgramKilled` to `130`/`143`.
- **Colors and `NO_COLOR`**: Adapt via `tea.RequestBackgroundColor` and `lipgloss.LightDark`, forcing `colorprofile.ASCII` whenever `NO_COLOR` is non-empty.

## Workflow

### 1. Add `urfave/cli/v3`

```bash
go get github.com/urfave/cli/v3@<version>
```

### 2. Wire signals and test the real binary

- Use `signalContext()` (`context.WithCancelCause`, `signal.Notify`, and immediate `signal.Stop`) from [main.go.template](templates/main.go.template) for distinct `130` and `143` exits.
- Reserve `signal.NotifyContext` for servers that exit `0` on graceful drain.
- Unit-test `cmd.Run` directly and build the binary into `t.TempDir()` in `package main_test` to prove `--version`, `--help`, env overrides, and exit `2`.
