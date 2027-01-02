# Packages

See [Claims](../README.md) and [CONTEXT.md](../CONTEXT.md).

## Package Architecture

Metadata:

- Packages: 15
- Direct imports: 54 (16 shown after transitive reduction)
- External deps: 14
- Proven by: [ARCH-LAYERS](../architecture.md#arch-layers-packages-follow-a-strict-one-way-layer-dag) ([`tests/claims/claim_architecture_test.go`](../../tests/claims/claim_architecture_test.go))
- Verified policies:
  - `forbid deps cmd/dot -> internal/testkit`
  - `forbid deps cmd/dot-ops -> internal/testkit`
  - `forbid external in internal/errs`
  - `forbid external in internal/fsx`
  - `strict acyclic layers`

```mermaid
flowchart TB
  accTitle: Package Architecture
  accDescr: Transitive reduction of the verified acyclic Go package dependency graph.
  cmd_dot["L8: cmd/dot"]
  cmd_dot_ops["L8: cmd/dot-ops"]
  internal_testkit["L7: internal/testkit"]
  internal_doctor["L6: internal/doctor"]
  internal_repoops["L6: internal/repoops"]
  internal_contextbudget["L5: internal/contextbudget"]
  internal_privacy["L5: internal/privacy"]
  internal_trust["L5: internal/trust"]
  internal_repo["L4: internal/repo"]
  internal_app["L3: internal/app"]
  internal_config["L2: internal/config"]
  internal_report["L1: internal/report"]
  internal_runner["L1: internal/runner"]
  internal_errs["L0: internal/errs"]
  internal_fsx["L0: internal/fsx"]
  cmd_dot --> internal_doctor
  cmd_dot --> internal_privacy
  cmd_dot_ops --> internal_repoops
  internal_testkit --> internal_repoops
  internal_doctor --> internal_contextbudget
  internal_doctor --> internal_trust
  internal_repoops --> internal_contextbudget
  internal_contextbudget --> internal_app
  internal_privacy --> internal_app
  internal_trust --> internal_repo
  internal_repo --> internal_app
  internal_app --> internal_config
  internal_app --> internal_runner
  internal_config --> internal_report
  internal_report --> internal_fsx
  internal_runner --> internal_errs
```

| Layer                | Package                  | Description                                                                                                    |
| -------------------- | ------------------------ | -------------------------------------------------------------------------------------------------------------- |
| L8 (CLI Entrypoints) | `cmd/dot`                | Command dot manages workstation privacy, repo sync, folder trust, and context budgets.                         |
| L8 (CLI Entrypoints) | `cmd/dot-ops`            | Command dot-ops runs repository maintenance mutators for fmind/dot.                                            |
| L7 (Test Harness)    | `internal/testkit`       | Package testkit provides isolated test binaries, fake runners, temp environments, and repo-root helpers.       |
| L6 (Orchestration)   | `internal/doctor`        | Package doctor runs read-only workstation sync, Git signing, and agent hygiene checks.                         |
| L6 (Orchestration)   | `internal/repoops`       | Package repoops provides shared repository-maintenance helpers for dot-ops and offline contract tests.         |
| L5 (Domains)         | `internal/contextbudget` | Package contextbudget measures startup token budgets and duplicate names for AGENTS.md, skills, and subagents. |
| L5 (Domains)         | `internal/privacy`       | Package privacy scans files, staged Git blobs, and history for private identifiers and tokens.                 |
| L5 (Domains)         | `internal/trust`         | Package trust manages additive folder trust across Antigravity, Copilot, and Pi configurations.                |
| L4 (Repositories)    | `internal/repo`          | Package repo discovers configured Git repositories and implements status and fast-forward pull.                |
| L3 (Runtime)         | `internal/app`           | Package app holds shared CLI runtime state, streams, signal handling, and dot.yaml loading.                    |
| L2 (Config)          | `internal/config`        | Package config loads, validates, and reports dot.yaml settings and built-in defaults.                          |
| L1 (IO and Output)   | `internal/report`        | Package report formats aligned tables, ANSI styling, deterministic JSON output, and sanitized text.            |
| L1 (IO and Output)   | `internal/runner`        | Package runner executes bounded subprocesses with parallel fan-out and secret redaction.                       |
| L0 (Foundations)     | `internal/errs`          | Package errs defines typed CLI exit, usage, timeout, git, and coded error values.                              |
| L0 (Foundations)     | `internal/fsx`           | Package fsx provides symlink-safe file reads, atomic writes, and path helpers.                                 |

### External Dependencies

| Package                  | External Import                          |
| ------------------------ | ---------------------------------------- |
| `cmd/dot`                | `github.com/urfave/cli/v3`               |
| `internal/testkit`       | `github.com/pelletier/go-toml/v2`        |
| `internal/testkit`       | `go.yaml.in/yaml/v4`                     |
| `internal/testkit`       | `golang.org/x/sync/singleflight`         |
| `internal/doctor`        | `golang.org/x/sync/errgroup`             |
| `internal/contextbudget` | `go.yaml.in/yaml/v4`                     |
| `internal/contextbudget` | `go.yaml.in/yaml/v4/plugin/aliasdata`    |
| `internal/contextbudget` | `go.yaml.in/yaml/v4/plugin/loaderlimits` |
| `internal/privacy`       | `golang.org/x/sync/errgroup`             |
| `internal/config`        | `go.yaml.in/yaml/v4`                     |
| `internal/config`        | `go.yaml.in/yaml/v4/plugin/aliasdata`    |
| `internal/config`        | `go.yaml.in/yaml/v4/plugin/loaderlimits` |
| `internal/report`        | `golang.org/x/term`                      |
| `internal/runner`        | `golang.org/x/sync/errgroup`             |
