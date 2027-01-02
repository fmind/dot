# Claims Context

`dot` manages workstation configuration, repository sync, folder trust, privacy scans, and agent context budgets through one deterministic Go CLI.

Code is for details and `claims/` is for high-level understanding. Start with [claims/README.md](README.md) to browse verified behavior and open work.

## Architectural Rationale

- **Offline black-box acceptance specs**: Every claim drives either the compiled `dot` CLI binary or public `internal/` entry points inside isolated temporary homes and Git repositories so CI never depends on workstation state or network access.
- **Strict one-way package layers**: `packages.Check` audits production imports across `cmd/` and `internal/` so foundational helpers stay dependency-free and entrypoints never import `internal/testkit`.
- **Execution-grounded diagrams and requirement traceability**: `claims/diagrams/packages.md` and `claims/diagrams/system.md` compile from passing claims, while `claims/diagrams/requirements.md` tracks `Spec.Requires` dependencies across modules.
- **Shared workstation test harness**: `internal/testkit` supplies `DotBinary`, isolated environments, and subprocess helpers used across `tests/claims/`, `tests/workstation/`, and `tests/skills/`.

## Agreed Assumptions

- **Go stdlib baseline**: Targets Go 1.27+ with `CGO_ENABLED=0` and zero external dependencies in `go-claims`, keeping `dot/go.mod` lean.
- **Synthetic fixtures only**: All claim tests run offline under `TZ=UTC` using temporary homes, bare local Git remotes, and runtime-constructed tokens so scanners never flag committed test files.
- **Single-pass CI verification**: `mise run test` builds `dot/dist/dot` and runs `go tool go-claims check -race ./... -- -shuffle=on -cover` to verify race safety, coverage, and report drift together.

## Runtime & Safety Budgets

- **Context discovery limits**: `dot context --check` enforces 5,000 instruction plus skill tokens and 2,000 subagent tokens per scope, failing on duplicate skill or subagent names.
- **Config safety limits**: `dot.yaml` loading rejects files over 1 MiB, YAML nesting deeper than 64 levels, YAML aliases, and unknown fields without echoing invalid input values.
- **Subprocess timeouts**: `dot` bounds Git status probes to 30 s, fast-forward pulls to 120 s, and doctor probes to 45 s with isolated process groups.

## Non-Goals

- No live GitHub, GCP, or host-HOME mutations inside `dot/tests/claims/`.
- No hand-edited generated files under `dot/claims/` (keep rationale, assumptions, budgets, and non-goals here in `CONTEXT.md`).
