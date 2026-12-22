---
name: opengrep
description: "Run local intrafile and cross-file taint SAST scans with opengrep."
---

# Opengrep

Run local semantic and taint SAST with `opengrep`, a standalone LGPL-2.1 binary with zero Python or server dependency.

Use Ruff `S*`, [trivy](trivy/GUIDE.md), and [arbitre](../../github/references/arbitre.md) as the baseline, `ast-grep` for structural invariants, and `opengrep` for custom `.opengrep/rules/` taint rules.

## Commands

### Scan modes

- **Keep rules offline**: Store rules in `.opengrep/rules/`, pass `--strict` on every gate, and never fetch mutable `git+` refs.
- **Cross-file taint scope**: `--enable-interfile` only affects rules declaring `interfile: true` in YAML, otherwise adding ~25 to 35% overhead.

```bash
# local rules with intrafile + cross-file taint, suppression audit, and bounds:
opengrep scan --config .opengrep/rules --taint-intrafile --enable-interfile \
  --interfile-depth=3 --interfile-timeout=30 --max-memory=4096 --timeout=5 \
  --disable-nosem --dataflow-traces --error --strict .
# severity-filtered JSON or SARIF output for CI code scanning:
opengrep scan --config .opengrep/rules --taint-intrafile --disable-nosem --severity ERROR --severity WARNING --json-output=.cache/opengrep.json --error --strict .
opengrep scan --config .opengrep/rules --taint-intrafile --disable-nosem --severity ERROR --severity WARNING --sarif-output=.cache/opengrep.sarif --error --strict .
# diff-scoped scan against base ref (clean tree required):
opengrep scan --config .opengrep/rules --baseline-commit=origin/main --taint-intrafile --disable-nosem --error .
# ad-hoc hunt and rule verification:
opengrep scan --lang python --pattern '<pattern>' --quiet .
opengrep test .opengrep/rules && opengrep validate .opengrep/rules
```

## Rulepack freshness and licensing

- **`opengrep/opengrep-rules` is archived read-only**: Its stale snapshot lacks `httpx2`, `psycopg` v3, modern FastAPI, and `joserfc` rules, carries Commons Clause v1.0, and has only one `interfile: true` Python rule.
- **Avoid wholesale `python/` or IaC scans**: `opengrep-rules/python/` carries ~29% non-security rules, while `terraform/` and `yaml/github-actions/` duplicate Trivy and `arbitre`.
- **Scope vendored subsets**: Pin any vendored `*/security/` subset to a commit SHA and pair it with `.opengrep/rules/` or [CodeQL](../templates/codeql.yml).

## Project CI / Mise task (opt-in)

Pin `opengrep` in `mise.toml` with `mise use --pin` before wiring `check:sast`, and fail the gate when JSON output reports skipped or timed-out files.

```toml
[tools."github:opengrep/opengrep"]
bin = "opengrep"
version = "<version>"

[tools."github:opengrep/opengrep".platforms]
linux-arm64 = { asset_pattern = "opengrep_linux_aarch64" }
linux-x64 = { asset_pattern = "opengrep_linux_x86" }
macos-arm64 = { asset_pattern = "opengrep_osx_arm64" }
```

## Gotchas

### Gates and suppressions

- **Block `--config auto`**: It sends the project URL to the Semgrep Registry on private or client repos.
- **Pass `--error` and `--strict`**: Scans exit `0` on findings by default, and `--strict` catches invalid YAML instead of failing open.
- **Audit suppressions**: Keep `--disable-nosem` during reviews so `nosem`, `nosemgrep`, and `noopengrep` comments cannot hide hits.

### Scope and licensing

- **Git-ignored files and `.semgrepignore`**: Pass `--no-git-ignore` to scan ignored files or submodules, and `--x-ignore-semgrepignore-files` only when overriding `.semgrepignore`.
- **Clean tree for baselines**: `--baseline-commit` aborts on unstaged changes or missing refs.
- **Verify rule licenses**: The engine is LGPL-2.1, while `opengrep-rules` adds Commons Clause v1.0 and `semgrep-rules` uses Semgrep Rules License v1.0.

## Documentation

- [Opengrep](https://www.opengrep.dev/)
- [opengrep](https://github.com/opengrep/opengrep)
- [opengrep releases](https://github.com/opengrep/opengrep/releases)
- [opengrep-rules](https://github.com/opengrep/opengrep-rules)
- [code-review](code-review/GUIDE.md)
- [betterleaks](betterleaks.md)
- [trivy](trivy/GUIDE.md)
- [sonarqube](sonarqube.md)
