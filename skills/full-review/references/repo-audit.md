---
name: repo-audit
description: "Whole-repo audit dimensions for dead code, clones, sizing, and security."
---

# Whole-Repo Audit Dimensions and Rules

Supporting checklists for [Full Review](../SKILL.md).

## Dimension Checks

### Correctness and simplicity

- **Works**: Tasks and CLIs exit zero ([smoke](smoke.md)), failure/boundary/race tests pass, and authorized endpoints respond.
- **Current and simple**: Upgrade outdated deps on request ([upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md)).
- **Cohesive sizing**: Flag module bloat (`~500` LOC guideline, `~750` in Go) plus net LOC, flag, and dependency creep.

### Dead code, clones, and bloat

- **Dead code and clones**: Probe dead code (`vulture` in Python, `deadcode` in Go), copy-paste clones (`pylint` `duplicate-code`), and orphan files.
- **Prose and pattern bloat**: Check known structural patterns (`ast-grep`) and prose bloat ([trim](../../skillify/references/trim.md), `vale`).

```bash
# zero-install dead-code and copy-paste clone probes:
UV_MALWARE_CHECK=1 uvx 'vulture==<version>' src tests --min-confidence 60 --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'
UV_MALWARE_CHECK=1 uvx 'pylint==<version>' --recursive=y --disable=all --enable=duplicate-code --ignore-imports=yes --ignore-signatures=yes --min-similarity-lines=8 src
go run golang.org/x/tools/cmd/deadcode@<version> ./...
```

### Consistency and security

- **Repo alignment**: Align versions, [repo settings](../../github/references/repository/GUIDE.md), [bootstrap](../../github/references/bootstrap.md), CI/hooks ([mise](../../mise/SKILL.md)), and ignores ([update-ignores](update-ignores.md)).
- **Security and docs**: Scan via [code-security](../../code-security/SKILL.md) and [sonarqube](../../code-security/references/sonarqube.md), and sync [docs](../../docs/references/repository/GUIDE.md).
- **Performance**: Fix measured bottlenecks ([Python](../../python/references/performance.md), [Go](../../go/references/performance.md)).

```bash
# verify context budgets and shadowing:
dot context --check
```

### History and friction

- **Pre-release history**: Inspect recent `git log` and local transcripts to catch recurring corrections, skill extraction candidates, and regressions before release.

## Structural Search (`ast-grep`)

Use `ast-grep` for syntax-aware searches and persistent invariant rules instead of brittle regexes.

- **Ad-hoc queries**: Use `$A` for one node and `$$$ARGS` for variadic args, and use a YAML `has:` rule via `ast-grep scan` for position-independent keyword arguments like `shell=True`.
- **Committed rule gates**: Declare `ruleDirs` and `testDirs` in `sgconfig.yml`, author YAML rules under `.ast-grep/rules/*.yml` with a remediation `message:`, and run `ast-grep scan` and `ast-grep test` in CI.

```bash
ast-grep run -l py -p 'yaml.load($$$ARGS)' src/
ast-grep scan
ast-grep test
```

## Concurrency & Incident Rules

- **Load assumptions**: State expected or assumed load before evaluating scale.
- **Concurrency risks**: Check TOCTOU races, unshared in-process state, N+1 queries, and unbounded growth, without adding layers heavier than the fix.

## Documentation

- [Vulture](https://github.com/jendrikseipp/vulture)
- [ast-grep](https://ast-grep.github.io/)
- [runbook-postmortem](../../docs/references/runbook-postmortem.md)
