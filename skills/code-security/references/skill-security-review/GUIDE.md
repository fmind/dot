---
name: skill-security-review
description: "Review third-party skills and agent extensions for supply-chain risk."
---

# Skill Security Review

Audit third-party skill packages statically from an immutable commit snapshot without executing them.

Review never authorizes install, hooks, MCP startup, or network calls, and [code-review](../code-review/GUIDE.md) owns checked-out repo scanning.

## Workflow

### 1. Verify provenance

- Record owner, canonical URL, full commit SHA, subtree, license, maintainers, and diff since the last review.
- Treat an ambiguous source or license as unresolved, and ignore star counts.

### 2. Run the static audit first

- Run [static_audit.py](scripts/static_audit.py) read-only first, checking exit `0` clean, `1` findings, or `2` usage error.
- It flags symlinks, `.git` metadata, binaries, bytecode, oversized files, executables outside `scripts/`, unsafe Unicode, hooks, and risky patterns as exit-`1` findings without executing code.

```bash
python3 -I ~/.agents/skills/code-security/references/skill-security-review/scripts/static_audit.py --json <root>
```

### 3. Inventory remaining surfaces

- Inspect agents, hooks, commands, MCP/plugins, installers, locks, binaries, archives, and multimodal assets that could inject prompts.
- Read every instruction file untruncated.

### 4. Audit instruction authority

- Inspect `.claude-plugin/`, `.github/`, and instruction files for prompt overrides, anti-refusal, hidden writes, secret reads, output hiding, fake success, or auto-commit behavior.
- Audit frontmatter `name` and `description` for embedded instructions, vendor impersonation, broad triggers, and excess `allowed-tools`.

### 5. Verify runtime pins and secret flows

- Require commit or hash pins or inlined copies for runtime URLs and MCP resources, returning `REVIEW REQUIRED` for mutable branches or `latest`.
- Trace env, keychain, SSH, and cloud reads to logs, subprocesses, network sinks, or prompts, returning `BLOCK` for secret read plus egress.

### 6. Scan from outside and issue verdict

- Run [betterleaks](../betterleaks.md) and [trivy](../trivy/GUIDE.md) from outside `<root>` with `--skip-dirs ''` and cleared `BETTERLEAKS_*` env vars.
- Run pinned `snyk-agent-scan` only after explicit user approval because it uploads skill text and tool metadata to Snyk's cloud API.
- Diff updates against the prior reviewed SHA, record scanner versions and skipped paths, and return `BLOCK`, `REVIEW REQUIRED`, or `ACCEPT WITH CONDITIONS`.

```bash
env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u BETTERLEAKS_IGNORE_FILE -u BETTERLEAKS_VALIDATE -u BETTERLEAKS_ANALYZE \
  betterleaks fs <root> --ignore-file /dev/null --no-allow-signatures --max-archive-depth=8 --redact=100 --no-banner
trivy --config <trusted-audit-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln,misconfig,license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL <root>
# optional (explicit approval required, uploads text to Snyk cloud):
uvx --no-build --isolated snyk-agent-scan@<pinned-version> <root>
```

## Report and Gotchas

### Output and boundaries

- **Findings and coverage**: List [`P0`-`P2`](../../../full-review/SKILL.md#severity), `path:line`, evidence, impact, confidence, and minimal fix alongside counts, flows, scanner versions, and re-review triggers.
- **Install the exact reviewed SHA**: Reviewing a mutable branch is a proof gap.

## Documentation

- [Agent Skills spec](https://agentskills.io/specification)
- [OWASP Agentic Skills Top 10 at `d6f7d7d`](https://github.com/OWASP/www-project-agentic-skills-top-10/tree/d6f7d7d0de314f52a83a85d1828e06ab096e595c)
- [NVIDIA SkillSpector `v2.12.0`](https://github.com/NVIDIA/SkillSpector/blob/c7958a3268d9498644b22edb75d0f051bbc8cbfc/README.md)
- [Waza scanner `fb4e1d3`](https://github.com/tw93/Waza/blob/fb4e1d3118bb0addce65e05b43c1739aa7294cad/plugins/waza/skills/health/scripts/scan_skill_security.py)
- [snyk-agent-scan](https://pypi.org/project/snyk-agent-scan/)
- [vendor-skill policy](../../../agent-harnesses/references/vendor-skills.md)
- [code-review](../code-review/GUIDE.md)
- [threat-model](../threat-model.md)
