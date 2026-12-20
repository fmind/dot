# Trusted Scanners

Scan a candidate snapshot for secrets, vulnerabilities, misconfigurations, and licenses without executing it. The [parent guide](../GUIDE.md) owns manual pattern checks and the verdict.

## Workflow

1. **Run outside `<root>`** with explicit trusted configs/ignorefiles so candidate files or `betterleaks:allow` / `gitleaks:allow` comments cannot suppress hits:
   - Never run `--follow-symlinks` on untrusted bundles, clear `BETTERLEAKS_*` env vars (including `BETTERLEAKS_IGNORE_FILE`, `BETTERLEAKS_VALIDATE`, `BETTERLEAKS_ANALYZE`), and rely on embedded defaults (note the built-in default `prefilter` still skips `node_modules/`, `venv/lib`, and `.svg`).
   - Pass `--skip-dirs ''` to Trivy so reused repo configs never skip `.claude`/`.gemini`/`.agents` or bundled deps:

   ```bash
   env -u BETTERLEAKS_CONFIG -u BETTERLEAKS_CONFIG_TOML -u BETTERLEAKS_IGNORE_FILE -u BETTERLEAKS_VALIDATE -u BETTERLEAKS_ANALYZE \
     betterleaks fs <root> --ignore-file /dev/null --no-allow-signatures --max-archive-depth=8 --redact=100 --no-banner
   trivy --config <trusted-audit-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln,misconfig,license --license-full --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL <root>
   ```

1. **Optional MCP & skill prompt-injection sweep (`snyk-agent-scan`)**: requires explicit user or client approval before scanning private or client skills/MCP configs (it uploads skill text and tool metadata to Snyk's cloud API). Run a pinned ephemeral scanner inside an isolated sandbox (never allow live untrusted `stdio` MCP execution without containment), passing `<root>` positionally:

   ```bash
   UV_MALWARE_CHECK=1 uvx --preview-features malware-check --no-build --isolated snyk-agent-scan@<pinned-version> <root>
   ```

1. **Record versions, configs, and skipped paths.** Instruction authority, Unicode smuggling, and code behavior remain manual-review items.

## Documentation

- [betterleaks](../../betterleaks.md) · [trivy](../../trivy/GUIDE.md) · [snyk-agent-scan](https://pypi.org/project/snyk-agent-scan/)
