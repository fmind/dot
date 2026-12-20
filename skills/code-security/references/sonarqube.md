---
name: sonarqube
description: "SonarQube quality gates, issues, local scans, and server AI gates via sonar."
---

# SonarQube CLI (`sonar`)

Inspect quality gates, triage code and dependency findings, and run local diff scans with `sonar` (`sonarqube-cli` is project-pinned via `mise use --pin sonarqube-cli`, not globally installed in `fmind/dot`). [code-review](code-review/GUIDE.md) orders the full repository security review.

## Workstation Auth & Privacy

`fmind/dot` does not pre-seed SonarQube config. For opt-in local use, export `SONARQUBE_CLI_KEYCHAIN_FILE=~/.sonar/sonarqube-cli/tokens.json` (`0600`) to avoid macOS Keychain modal prompts, and write `telemetry.enabled=false` to `~/.sonar/sonarqube-cli/cli-config.properties`.

- **Verify session read-only**: Run `sonar auth status` to confirm the expected `https://` server, organization, and token validity (in CI or headless runs, use `SONAR_TOKEN` from a secret store, never CLI args). Before running `sonar` inside an untrusted repo, inspect `.sonar-config.json` and `sonar-project.properties` to confirm no untrusted or non-HTTPS `sonar.host.url` can redirect tokens or trigger uploads.
- **Never print or copy token files**: Never inspect `~/.sonar/sonarqube-cli/tokens.json`, pass tokens on argv, or commit `.sonar-config.json` with private server hostnames into public repos.

## Workflow

### 1. Check quality gate and server issues (bounded JSON)

- Remember server quality-gate status reflects the latest CI `sonar-scanner` upload (not local uncommitted edits).
- Add `--pull-request <id>` or `--branch <name>` (mutually exclusive), scope to a file with positional `[file]` on `sonar quality-gate status` vs `--file <path>` on `sonar list issues`, and filter `--severities MEDIUM,HIGH,BLOCKER` (Multi-Quality Rule mode) or `MAJOR,CRITICAL,BLOCKER` (Standard mode) alongside Security Hotspots so medium-severity security findings are not dropped.

```bash
sonar quality-gate status --project <project-key> --format json
sonar list issues --project <project-key> --new-code --page-size 100 --format json
```

### 2. Scan local diffs and secrets (respecting upload boundaries)

- Only `sonar analyze secrets` runs strictly locally without uploading source code. Bare `sonar analyze` (`--staged`, `--base`, `--file`, `--depth DEEP`) uploads changed files to server-side Sonar Vortex whenever configured.
- Diff flags (`--staged`, `--base`) skip untouched and untracked files, while `--file <path>` runs at `STANDARD` depth unless `--depth DEEP` is passed.
- Treat `sonar analyze secrets` and `sonar analyze dependency-risks` as complements to (never replacements for) [betterleaks](betterleaks.md), `uv audit`, and [trivy](trivy/GUIDE.md), and never log raw `sonar analyze secrets` output without redaction.

```bash
# strictly local secrets scan (no server upload):
sonar analyze secrets <paths> --format json
# server-assisted diff scans (uploads changed files to Sonar Vortex; requires approval):
sonar analyze --staged --format json
sonar analyze --base main --depth DEEP --format json
```

### 3. Verify fixes

- Re-run the approved `sonar analyze --file <path> --depth DEEP --format json` check and confirm server quality-gate status after CI `sonar-scanner` analysis completes.

## Hard Boundaries

- **Gate every server-upload and AI command**: Bare `sonar analyze` (all non-`secrets` modes), `sonar analyze agentic` (Vortex without secrets), `sonar analyze dependency-risks` (uploads manifests and lockfiles), and `sonar remediate` (SonarQube Cloud AI edits) all upload data or run server-side AI. Every one requires explicit user approval and customer data-residency clearance (only `sonar analyze secrets` is strictly local).
- **Never run `sonar integrate`**: `fmind/dot` manages Antigravity, Copilot, and Git hooks centrally, while `sonar integrate` rewrites host settings and hooks.
- **Treat secret findings as incidents**: Never silence a real credential with `sonar allowlist secrets`, containing and rotating it per [betterleaks](betterleaks.md) instead.

## Documentation

- [SonarQube CLI docs](https://docs.sonarsource.com/sonarqube-cli)
- [Environment variables](https://docs.sonarsource.com/sonarqube-cli/using-sonarqube-cli/environment-variables)
- Companion guides: [code-review](code-review/GUIDE.md), [betterleaks](betterleaks.md), [trivy](trivy/GUIDE.md).
