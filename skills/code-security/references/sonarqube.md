---
name: sonarqube
description: "SonarQube quality gates, issues, local scans, and server AI gates via sonar."
---

# SonarQube CLI (`sonar`)

Inspect quality gates, triage code and dependency findings, and run local diff scans with `sonar` (`sonarqube-cli` is project-pinned via `mise use --pin sonarqube-cli`, not globally installed in `fmind/dot`). [code-review](code-review/GUIDE.md) orders the full repository security review.

## Workstation Auth & Privacy

`fmind/dot` sets `SONARQUBE_CLI_KEYCHAIN_FILE=~/.sonar/sonarqube-cli/tokens.json` (`0600`) so `sonar` never triggers macOS Keychain modal prompts, and seeds `telemetry.enabled=false` in `~/.sonar/sonarqube-cli/cli-config.properties`.

1. **Verify session read-only**: run `sonar auth status` to confirm the expected `https://` server, organization, and token validity (for CI/headless runs, use `SONAR_TOKEN` from a secret store, never CLI arguments). Before running `sonar` inside any third-party or untrusted repo, inspect `.sonar-config.json` and `sonar-project.properties` to verify no untrusted or non-HTTPS `sonar.host.url` can redirect tokens or trigger uploads.
1. **Never print or copy token files**: never inspect `~/.sonar/sonarqube-cli/tokens.json`, pass tokens on argv, or commit `.sonar-config.json` with private server hostnames into public repos.

## Workflow

1. **Check quality gate and server issues (bounded JSON)**:

   ```bash
   sonar quality-gate status --project <project-key> --format json
   sonar list issues --project <project-key> --new-code --page-size 100 --format json
   ```

   Server quality-gate status reflects the latest CI `sonar-scanner` upload (not local uncommitted edits). Add `--pull-request <id>` or `--branch <name>` (mutually exclusive). Scope to a file with positional `[file]` on `sonar quality-gate status` vs `--file <path>` on `sonar list issues`, and filter `--severities MEDIUM,HIGH,BLOCKER` (Multi-Quality Rule mode) or `MAJOR,CRITICAL,BLOCKER` (Standard mode) alongside Security Hotspots so medium-severity security findings are not dropped.

1. **Scan local diffs before pushing**:

   ```bash
   sonar analyze --staged --format json
   sonar analyze --base main --depth DEEP --format json
   ```

   Diff flags (`--staged`, `--base`) skip untouched and untracked files. Use `--file <path>` for targeted files, which runs at `STANDARD` depth by default (add `--depth DEEP` for cross-file taint and dataflow analysis). `sonar analyze secrets <paths>` and `sonar analyze dependency-risks` complement, never replace, [betterleaks](betterleaks.md), `uv audit`, and [trivy](trivy/GUIDE.md). Never forward or log raw `sonar analyze secrets` output without redaction.

1. **Verify fixes**: re-run `sonar analyze --file <path> --depth DEEP --format json` locally (including cross-file taint/dataflow) and confirm server quality-gate status after CI `sonar-scanner` analysis completes.

## Hard Boundaries

- **Gate server-side AI & upload commands**: `sonar analyze agentic` uploads source to server-side Vortex analysis, `sonar analyze dependency-risks` uploads dependency manifests/lockfiles to the SonarQube server, and `sonar remediate` triggers SonarQube Cloud AI code edits. All three require explicit user approval and customer data-residency clearance.
- **Never run `sonar integrate`**: `fmind/dot` manages Antigravity, Copilot, and Git hooks centrally. `sonar integrate` rewrites host settings and hooks.
- **Treat secret findings as incidents**: never silence a real credential with `sonar allowlist secrets`. Instead, contain and rotate it per [betterleaks](betterleaks.md).

## Documentation

- [SonarQube CLI docs](https://docs.sonarsource.com/sonarqube-cli/) · [Environment variables](https://docs.sonarsource.com/sonarqube-cli/using-sonarqube-cli/environment-variables)
- Companion guides: [code-review](code-review/GUIDE.md), [betterleaks](betterleaks.md), [trivy](trivy/GUIDE.md).
