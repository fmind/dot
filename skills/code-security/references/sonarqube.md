---
name: sonarqube
description: "SonarQube quality gates, issues, local scans, and server AI gates via sonar."
---

# SonarQube CLI (`sonar`)

Inspect quality gates, triage code and dependency findings, and run local diff scans with project-pinned `sonarqube-cli`.

## Workstation auth and privacy

`fmind/dot` does not pre-seed SonarQube config.

- **Avoid macOS Keychain prompts**: Export `SONARQUBE_CLI_KEYCHAIN_FILE=~/.sonar/sonarqube-cli/tokens.json` with mode `0600` and set `telemetry.enabled=false` in `~/.sonar/sonarqube-cli/cli-config.properties`.
- **Verify session read-only**: Check the expected `https://` server, organization, and token validity before running scans, using `SONAR_TOKEN` from a secret store in CI.
- **Inspect repo config first**: Audit `.sonar-config.json` and `sonar-project.properties` inside untrusted repos so no untrusted or non-HTTPS `sonar.host.url` redirects tokens.
- **Protect token files**: Never inspect `~/.sonar/sonarqube-cli/tokens.json`, pass tokens on argv, or commit private server hostnames to public repos.

```bash
# verify active server, org, and token read-only:
sonar auth status
```

## Workflow

### 1. Check quality gate and server issues

- **Server snapshot lag**: Quality-gate status reflects the latest CI `sonar-scanner` upload rather than local uncommitted edits.
- **Scope PR or branch**: Pass `--pull-request <id>` or `--branch <name>` mutually exclusively.
- **Scope files**: Use positional `[file]` on `sonar quality-gate status` versus `--file <path>` on `sonar list issues`.
- **Filter severities**: Pass `--severities MEDIUM,HIGH,BLOCKER` in MQR mode or `MAJOR,CRITICAL,BLOCKER` in Standard mode alongside Security Hotspots.

```bash
sonar quality-gate status --project <project-key> --format json
sonar list issues --project <project-key> --new-code --page-size 100 --format json
```

### 2. Scan local diffs and secrets

- **Check upload boundaries first**: See [Hard boundaries](#hard-boundaries) before running any command other than `sonar analyze secrets`.
- **Diff and depth flags**: `--staged` and `--base` skip untouched and untracked files, while `--file <path>` defaults to `STANDARD` depth unless `--depth DEEP` is passed.
- **Use as complements**: Pair `sonar analyze secrets` and `dependency-risks` with [betterleaks](betterleaks.md), `uv audit`, and [trivy](trivy/GUIDE.md), and redact raw secret output.

```bash
# strictly local secrets scan (no server upload):
sonar analyze secrets <paths> --format json
# server-assisted diff scans (uploads changed files to Sonar Vortex, requires approval):
sonar analyze --staged --format json
sonar analyze --base main --depth DEEP --format json
```

### 3. Verify fixes

- Re-run the approved deep file scan and confirm server quality-gate status after CI `sonar-scanner` completes.

```bash
# approved server-assisted file check:
sonar analyze --file <path> --depth DEEP --format json
```

## Hard boundaries

- **Only `sonar analyze secrets` is strictly local**: Bare `sonar analyze`, `sonar analyze agentic`, `sonar analyze dependency-risks`, and `sonar remediate` upload code, manifests, or lockfiles or run Sonar Vortex AI, so each requires explicit approval and data-residency clearance.
- **Never run `sonar integrate`**: `fmind/dot` manages Antigravity, Copilot, and Git hooks centrally, while `sonar integrate` rewrites host settings and hooks.
- **Treat secret findings as incidents**: Never silence real credentials with `sonar allowlist secrets`, rotating them per [betterleaks](betterleaks.md) instead.

## Documentation

- [SonarQube CLI docs](https://docs.sonarsource.com/sonarqube-cli)
- [Environment variables](https://docs.sonarsource.com/sonarqube-cli/using-sonarqube-cli/environment-variables)
- [code-review](code-review/GUIDE.md)
- [betterleaks](betterleaks.md)
- [trivy](trivy/GUIDE.md)
