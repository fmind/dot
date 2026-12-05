---
name: opengrep
description: "Run local intrafile and cross-file taint SAST scans with opengrep."
---

# Opengrep

Run local semantic and taint SAST with `opengrep` (standalone LGPL-2.1 binary, zero Python or server dependency); [code-review](code-review/GUIDE.md) orders the full audit. Use Ruff `S*` ([Python foundation](../../python/references/foundation/GUIDE.md)), [trivy](trivy/GUIDE.md), and [jactionlint](../../github/references/jactionlint.md) as the fast baseline for static Python/IaC/workflow patterns, `ast-grep` for lightweight structural repo invariants, and `opengrep` for custom local `.opengrep/rules/` taint/dataflow rules (FastAPI/Litestar routes, `httpx2` SSRF, `pathlib` traversal, `psycopg` v3 / `sqlite3` SQLi, command injection) that Ruff cannot trace.

## Commands

```bash
# Local or vendored rules with intrafile + cross-file taint, suppression audit, and bounded resources
opengrep scan --config .opengrep/rules --taint-intrafile --enable-interfile \
  --interfile-depth=3 --interfile-timeout=30 --max-memory=4096 --timeout=5 \
  --disable-nosem --dataflow-traces --error --strict .

# Severity-filtered JSON or SARIF output for triage and CI code scanning (inspect skipped/timed-out counts)
opengrep scan --config .opengrep/rules --taint-intrafile --disable-nosem --severity ERROR --severity WARNING --json-output=.cache/opengrep.json --error --strict .
opengrep scan --config .opengrep/rules --taint-intrafile --disable-nosem --severity ERROR --severity WARNING --sarif-output=.cache/opengrep.sarif --error --strict .

# Diff-scoped scan against a base ref (clean working tree required)
opengrep scan --config .opengrep/rules --baseline-commit=origin/main --taint-intrafile --disable-nosem --error .

# Ad-hoc semantic hunt and local rule verification
opengrep scan --lang python --pattern '<pattern>' --quiet .
opengrep test .opengrep/rules && opengrep validate .opengrep/rules
```

Keep rules offline in `.opengrep/rules/` and require `--strict` on every CI gate (never pass `--skip-invalid-configs` on gates, which silently drops broken rules, and never fetch mutable `git+<url>#<branch|tag>` refs). Note that `--enable-interfile` only runs cross-file taint for rules that explicitly set `interfile: true` in YAML; without it, cross-file analysis is a no-op with ~25–35% overhead.

## Rulepack Freshness & Licensing

- **`opengrep/opengrep-rules` is a frozen baseline**: its `main` snapshot dates from January 2025 (pre-`httpx2`, `psycopg` v3, modern FastAPI, `joserfc`), carries **LGPL-2.1 + Commons Clause v1.0** restrictions (check terms before commercial/consulting redistribution), and has zero `httpx`/`httpx2` or generic `pathlib` rules plus only one `interfile: true` Python rule.
- **Avoid wholesale `python/` or IaC scans**: scanning `opengrep-rules/python/` wholesale pulls ~29% non-security rules (including obsolete Python 3.6/3.7 rules and false positives on `@property` attributes like `ip.is_global`), while `terraform/` and `yaml/github-actions/` duplicate Trivy and `jactionlint` with higher noise. If you vendor a commit-SHA-pinned subset, scope strictly to specific `*/security/` subdirs and pair with custom `.opengrep/rules/` taint rules or [CodeQL](../templates/codeql.yml).

## Project CI / Mise Task (Opt-In)

Pin `opengrep` in the repository's `mise.toml` (and regenerate `mise.lock`) before wiring `check:sast`, never relying on global workstation tools in CI:

```toml
[tools."github:opengrep/opengrep"]
bin = "opengrep"
version = "2.1.0"

[tools."github:opengrep/opengrep".platforms]
linux-arm64 = { asset_pattern = "opengrep_linux_aarch64" }
linux-x64 = { asset_pattern = "opengrep_linux_x86" }
macos-arm64 = { asset_pattern = "opengrep_osx_arm64" }
```

Bound cross-file CI runs with `--interfile-depth=3`, `--interfile-timeout=30`, `--max-memory=4096`, and `--timeout=5`, and fail the gate (or report a coverage gap) when JSON output reports skipped or timed-out files.

## Gotchas

- **Never run `--config auto` on private or client repos**: it sends the project URL to the Semgrep Registry to select rules.
- **Pass `--error` and `--strict` on gates**: `opengrep scan` exits `0` on findings by default, and `--strict` catches invalid YAML and parse errors instead of failing open.
- **Audit inline suppressions**: `nosem`, `nosemgrep`, and `noopengrep` silence findings by default; keep `--disable-nosem` in security reviews and verify every inline suppression during PR review.
- **Git-tracked files & `.semgrepignore` (`2.1+`)**: `opengrep scan` skips untracked files inside Git repos (pass `--no-git-ignore` when auditing an untracked bundle), and `2.1+` reads `.semgrepignore` with gitignore semantics without reading `.gitignore` directly.
- **`--baseline-commit` requires a clean tree**: it aborts if unstaged changes exist or the commit/ref is missing.
- **Verify rule licenses before redistributing**: the `opengrep` engine is LGPL-2.1, while `opengrep-rules` (LGPL-2.1 + Commons Clause v1.0) and `semgrep-rules` (Semgrep Rules License v1.0) restrict redistribution and commercial/SaaS wrapping.

## Documentation

- [Opengrep](https://opengrep.dev) · [opengrep](https://github.com/opengrep/opengrep) · [opengrep-rules](https://github.com/opengrep/opengrep-rules) · [releases](https://github.com/opengrep/opengrep/releases)
- Companion guides: [code-review](code-review/GUIDE.md), [betterleaks](betterleaks.md), [trivy](trivy/GUIDE.md), [sonarqube](sonarqube.md).
