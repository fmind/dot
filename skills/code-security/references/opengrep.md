---
name: opengrep
description: "Run local intrafile and cross-file taint SAST scans with opengrep."
---

# Opengrep

Run local semantic and taint SAST with `opengrep` (standalone LGPL-2.1 binary, zero Python or server dependency). [code-review](code-review/GUIDE.md) orders the full audit. Use Ruff `S*` ([Python foundation](../../python/references/foundation/GUIDE.md)), [trivy](trivy/GUIDE.md), and [jactionlint](../../github/references/jactionlint.md) as the fast baseline, `ast-grep` for lightweight structural invariants, and `opengrep` for custom local `.opengrep/rules/` taint and dataflow rules (FastAPI/Litestar routes, `httpx2` SSRF, `pathlib` traversal, `psycopg` v3 / `sqlite3` SQLi, command injection) that Ruff cannot trace.

## Commands

- Keep rules offline in `.opengrep/rules/` and require `--strict` on every CI gate (never pass `--skip-invalid-configs` on gates or fetch mutable `git+<url>#<branch|tag>` refs).
- Note `--enable-interfile` only runs cross-file taint for rules that explicitly set `interfile: true` in YAML (otherwise it is a no-op with ~25 to 35% overhead).

```bash
# local or vendored rules with intrafile + cross-file taint, suppression audit, and bounded resources:
opengrep scan --config .opengrep/rules --taint-intrafile --enable-interfile \
  --interfile-depth=3 --interfile-timeout=30 --max-memory=4096 --timeout=5 \
  --disable-nosem --dataflow-traces --error --strict .

# severity-filtered JSON or SARIF output for triage and CI code scanning:
opengrep scan --config .opengrep/rules --taint-intrafile --disable-nosem --severity ERROR --severity WARNING --json-output=.cache/opengrep.json --error --strict .
opengrep scan --config .opengrep/rules --taint-intrafile --disable-nosem --severity ERROR --severity WARNING --sarif-output=.cache/opengrep.sarif --error --strict .

# diff-scoped scan against a base ref (clean working tree required):
opengrep scan --config .opengrep/rules --baseline-commit=origin/main --taint-intrafile --disable-nosem --error .

# ad-hoc semantic hunt and local rule verification:
opengrep scan --lang python --pattern '<pattern>' --quiet .
opengrep test .opengrep/rules && opengrep validate .opengrep/rules
```

## Rulepack Freshness & Licensing

- **`opengrep/opengrep-rules` is archived read-only**: Its `main` snapshot dates from January 2025 (pre-`httpx2`, `psycopg` v3, modern FastAPI, `joserfc`), carries LGPL-2.1 plus Commons Clause v1.0 restrictions, and has zero `httpx`/`httpx2` or generic `pathlib` rules plus only one `interfile: true` Python rule.
- **Avoid wholesale `python/` or IaC scans**: `opengrep-rules/python/` carries ~29% non-security rules (including obsolete Python 3.6/3.7 rules and false positives on `@property` attributes), while `terraform/` and `yaml/github-actions/` duplicate Trivy and `jactionlint`. If vendoring a commit-SHA-pinned subset, scope to specific `*/security/` subdirs and pair with `.opengrep/rules/` taint rules or [CodeQL](../templates/codeql.yml).

## Project CI / Mise Task (Opt-In)

Pin `opengrep` in the repository's `mise.toml` (and regenerate `mise.lock`) before wiring `check:sast`, bound cross-file CI runs with `--interfile-depth=3`, `--interfile-timeout=30`, `--max-memory=4096`, and `--timeout=5`, and fail the gate (or report a coverage gap) when JSON output reports skipped or timed-out files.

```toml
[tools."github:opengrep/opengrep"]
bin = "opengrep"
version = "2.1.0"

[tools."github:opengrep/opengrep".platforms]
linux-arm64 = { asset_pattern = "opengrep_linux_aarch64" }
linux-x64 = { asset_pattern = "opengrep_linux_x86" }
macos-arm64 = { asset_pattern = "opengrep_osx_arm64" }
```

## Gotchas

- **Never run `--config auto` on private or client repos**: It sends the project URL to the Semgrep Registry to select rules.
- **Pass `--error` and `--strict` on gates**: `opengrep scan` exits `0` on findings by default, and `--strict` catches invalid YAML and parse errors instead of failing open.
- **Audit inline suppressions**: `nosem`, `nosemgrep`, and `noopengrep` silence findings by default, so keep `--disable-nosem` in security reviews and verify every inline suppression in PR review.
- **Git-ignored files and `.semgrepignore` (`2.1+`)**: Inside Git repos, `opengrep scan` applies `.gitignore` (`--use-git-ignore` is default) and `.semgrepignore`. Pass `--no-git-ignore` when auditing gitignored files or submodules, and `--x-ignore-semgrepignore-files` only when overriding `.semgrepignore`.
- **`--baseline-commit` requires a clean tree**: It aborts if unstaged changes exist or the commit or ref is missing.
- **Verify rule licenses before redistributing**: The `opengrep` engine is LGPL-2.1, while `opengrep-rules` (LGPL-2.1 plus Commons Clause v1.0) and `semgrep-rules` (Semgrep Rules License v1.0) restrict redistribution and commercial or SaaS wrapping.

## Documentation

- [Opengrep](https://www.opengrep.dev/)
- [opengrep](https://github.com/opengrep/opengrep) ([releases](https://github.com/opengrep/opengrep/releases))
- [opengrep-rules](https://github.com/opengrep/opengrep-rules)
- Companion guides: [code-review](code-review/GUIDE.md), [betterleaks](betterleaks.md), [trivy](trivy/GUIDE.md), [sonarqube](sonarqube.md).
