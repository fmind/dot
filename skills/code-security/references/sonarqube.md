---
name: sonarqube
description: "SonarQube quality gates, issues, local scans, and server AI gates via sonar."
---

# SonarQube CLI (`sonar`)

Inspect quality gates, triage code and dependency findings, and run local diff scans with project-pinned `sonarqube-cli`.

## Workstation Auth & Privacy

`fmind/dot` does not pre-seed SonarQube config.

- **Avoid macOS Keychain prompts**: Export `SONARQUBE_CLI_KEYCHAIN_FILE=~/.sonar/sonarqube-cli/tokens.json` with mode `0600`.
- **Disable telemetry**: Set `telemetry.enabled=false` in `~/.sonar/sonarqube-cli/cli-config.properties`.
- **Verify session read-only**: Check `https://` server, org, and token validity via `sonar auth status`, using `SONAR_TOKEN` from a secret store in CI.
- **Inspect repo config first**: Audit `.sonar-config.json` and `sonar-project.properties` on untrusted repos so no non-HTTPS or rogue `sonar.host.url` redirects tokens.
- **Protect token files**: Never inspect `~/.sonar/sonarqube-cli/tokens.json`, pass tokens on argv, or commit private server hostnames to public repos.

## Workflow

### 1. Check quality gate and server issues

- **Server snapshot lag**: Quality-gate status reflects the latest CI `sonar-scanner` upload, not uncommitted edits.
- **Scope PR or branch**: Pass `--pull-request <id>` or `--branch <name>` mutually exclusively.
- **Scope files**: Use positional `[file]` on `sonar quality-gate status` versus `--file <path>` on `sonar list issues`.
- **Filter severities**: Pass `--severities MEDIUM,HIGH,BLOCKER` in MQR mode or `MAJOR,CRITICAL,BLOCKER` in Standard mode alongside Security Hotspots.

```bash
sonar auth status
sonar quality-gate status --project <project-key> --format json
sonar list issues --project <project-key> --new-code --page-size 100 --format json
```

### 2. Scan local diffs and secrets

- **Diff and depth flags**: `--staged` and `--base` skip untouched and untracked files. `--file <path>` defaults to `STANDARD` depth unless `--depth DEEP` is passed.
- **Use as complements**: Pair `sonar analyze secrets` and `dependency-risks` with [betterleaks](betterleaks.md), `uv audit`, and [trivy](trivy/GUIDE.md), redacting raw secret output.

```bash
# strictly local secrets scan (no server upload):
sonar analyze secrets <paths> --format json
# server-assisted scans (uploads code to Sonar Vortex, requires approval):
sonar analyze --staged --format json
sonar analyze --base main --depth DEEP --format json
sonar analyze --file <path> --depth DEEP --format json
```

## Hard Boundaries

- **Only `sonar analyze secrets` is local**: `analyze`, `analyze agentic`, `analyze dependency-risks`, and `remediate` upload payloads or run Sonar Vortex AI.
- Get explicit approval and data-residency clearance before running any server-assisted Sonar command.
- **Never run `sonar integrate`**: `fmind/dot` manages Antigravity, Copilot, and Git hooks centrally, while `sonar integrate` rewrites host settings and hooks.
- **Treat secret findings as incidents**: Never silence real credentials with `sonar allowlist secrets`, rotating them per [betterleaks](betterleaks.md) instead.
