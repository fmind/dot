# Whole-Repo Audit Dimensions and Rules

Supporting checklists for [Full Review](../SKILL.md).

## Dimension Checks

- **Works**: tasks and CLIs exit zero ([smoke](smoke.md)). Failure, boundary, and race tests pass, and authorized endpoints respond.
- **Current & Simple**: upgrade outdated deps on request ([upgrade-tools](../../mise/references/upgrade-tools/GUIDE.md)), and flag cohesive-boundary bloat (`~500` LOC/module guideline, `~750` in Go) plus net LOC, flag, and dependency creep.
- **Dead code, clones, & prose bloat**: probe dead code (`vulture` in Python, `go run golang.org/x/tools/cmd/deadcode@latest ./...` in Go), copy-paste clones (`pylint` `duplicate-code`), known structural patterns (`ast-grep`), orphan files, and prose bloat ([trim](../../skillify/references/trim.md), `vale`).
- **Consistent & Secure**: align versions, [repo settings](../../github/references/repository/GUIDE.md), [bootstrap](../../github/references/bootstrap.md), CI/hooks ([mise](../../mise/SKILL.md)), and ignores ([update-ignores](update-ignores/GUIDE.md)). Run `dot context --check`, scan via [code-security](../../code-security/SKILL.md) and [sonarqube](../../code-security/references/sonarqube.md), sync [docs](../../docs/references/repository/GUIDE.md), and fix bottlenecks ([Python](../../python/references/performance.md), [Go](../../go/references/performance.md)).
- **History & Friction (`history` / pre-release)**: inspect recent `git log` and recent local transcripts to catch recurring corrections, skill extraction candidates, and regressions before release.

```bash
# zero-install dead-code and copy-paste clone probes:
UV_MALWARE_CHECK=1 uvx --preview-features malware-check 'vulture==2.16' src tests --exclude '*/.venv/*' --ignore-decorators '@*_validator,@*.command,@*.callback'
UV_MALWARE_CHECK=1 uvx --preview-features malware-check 'pylint==4.2.0' --recursive=y --disable=all --enable=duplicate-code --ignore-imports=yes --ignore-signatures=yes --min-similarity-lines=8 src
```

## Structural Search (`ast-grep`)

Use `ast-grep` for syntax-aware searches and persistent invariant rules instead of brittle regexes:

- **Ad-hoc structural queries**: run `ast-grep run -l py -p 'yaml.load($$$ARGS)' src/` using `$A` for one node and `$$$ARGS` for variadic args (position-independent keyword-arg audits like `shell=True` need a YAML `has:` rule via `ast-grep scan` so trailing args are not missed).
- **Committed rule gates**: declare `ruleDirs` in `sgconfig.yml`, author YAML rules under `.ast-grep/rules/*.yml` with a remediation `message:`, and run `ast-grep scan` (and `ast-grep test` for rule fixtures) in CI.

## Concurrency & Incident Rules

- **Concurrency & scale**: state expected/assumed load. Check TOCTOU races, unshared in-process state, N+1 queries, and unbounded growth, and never add layers, flags, or docs heavier than the fix.
- **Live incidents & runbooks**: delegate operational runbooks, cutover plans, and blameless postmortems to [runbook-postmortem](../../docs/references/runbook-postmortem.md).
