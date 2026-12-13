# Trusted Scanners

Scan a candidate snapshot for secrets, vulnerabilities, misconfigurations, and licenses without executing it. The [parent guide](../GUIDE.md) owns manual pattern checks and the verdict.

## Workflow

1. **Run outside `<root>`** with explicit trusted configs/ignorefiles so candidate files or `betterleaks:allow` / `gitleaks:allow` comments cannot suppress hits:
   - Never run `betterleaks git` or `--follow-symlinks` on untrusted bundles, and clear `BETTERLEAKS_*`/`GITLEAKS_*` env vars.
   - Pass `--skip-dirs ''` to Trivy so reused repo configs never skip `.claude`/`.gemini`/`.agents` or bundled deps:

   ```bash
   env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u GITLEAKS_CONFIG -u GITLEAKS_CONFIG_TOML \
     betterleaks dir <root> --config <trusted-betterleaks.toml> --gitleaks-ignore-path /dev/null --ignore-gitleaks-allow --max-archive-depth=8 --redact=100 --no-banner
   trivy --config <trusted-audit-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln,misconfig,license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL <root>
   ```

1. **Optional MCP & skill prompt-injection sweep (`snyk-agent-scan`)**: for client MCP or third-party skill audits, run a pinned ephemeral scanner inside an isolated sandbox (never allow live untrusted `stdio` MCP execution without containment):

   ```bash
   UV_MALWARE_CHECK=1 uvx --preview-features malware-check --no-build --isolated snyk-agent-scan@<pinned-version> --skills <root>
   ```

1. **Record versions, configs, and skipped paths.** Instruction authority, Unicode smuggling, and code behavior remain manual-review items.

## Documentation

- [betterleaks](../../betterleaks.md) · [trivy](../../trivy/GUIDE.md) · [snyk-agent-scan](https://pypi.org/project/snyk-agent-scan/)
