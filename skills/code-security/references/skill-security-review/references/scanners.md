# Trusted Scanners

Scan a candidate snapshot for secrets, vulnerabilities, misconfigurations, and licenses without executing it; the [parent guide](../GUIDE.md) owns manual pattern checks and the verdict.

## Workflow

1. **Run outside `<root>`** with explicit trusted configs/ignorefiles so candidate files or `betterleaks:allow` / `gitleaks:allow` comments cannot suppress hits. Never run `betterleaks git` or `--follow-symlinks` on untrusted bundles, clear `BETTERLEAKS_*`/`GITLEAKS_*` env vars, pass explicit `--max-archive-depth=8`, and pass `--skip-dirs ''` to Trivy (alongside `--config`, `--ignorefile ''`, `--scanners vuln,misconfig,license --license-full`, and all severities) so reused repo configs never skip `.claude`/`.gemini`/`.agents` or bundled dependencies:

   ```bash
   env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML \
     betterleaks dir <root> --config <trusted-betterleaks.toml> --gitleaks-ignore-path /dev/null --ignore-gitleaks-allow --max-archive-depth=8 --redact=100 --no-banner
   trivy --config <trusted-audit-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln,misconfig,license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL <root>
   ```

1. **Optional MCP & skill prompt-injection sweep (`snyk-agent-scan`)**: for client MCP or third-party skill audits, run a pinned ephemeral scanner inside an isolated sandbox (never allow live untrusted `stdio` MCP execution without containment):

   ```bash
   uvx --isolated snyk-agent-scan@0.7.2 --skills <root>
   ```

1. **Record versions, configs, and skipped paths**; instruction authority, Unicode smuggling, and code behavior remain manual-review items.

## Documentation

- [betterleaks](../../betterleaks.md) · [trivy](../../trivy/GUIDE.md) · [snyk-agent-scan](https://pypi.org/project/snyk-agent-scan/)
