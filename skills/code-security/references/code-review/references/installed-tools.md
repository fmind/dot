# Installed Tool Auditing

Audit the exact `npm:` and `pypi:` graphs installed by mise: filter `mise ls --json --installed` to `active` entries (skipping aliases and stale versions) and inspect each install path in place without resolving replacement graphs.

- **npm tools (Trivy)**:
  - Run `trivy --config <reviewed-policy.yaml> fs --skip-dirs '' --ignorefile '' --scanners vuln --severity UNKNOWN,LOW,MEDIUM,HIGH,CRITICAL --ignore-unfixed=false --file-patterns 'pnpm:aube-lock\.yaml'` on the install directory.
  - Passing `--skip-dirs ''` and `--file-patterns` prevents Trivy from skipping `aube-lock.yaml` or `node_modules`; confirm a `pnpm` target appears.
- **pypi tools (pip-audit)**: run `UV_MALWARE_CHECK=1 uvx --no-build --preview-features malware-check --from 'pip-audit==2.10.1' pip-audit --path <site-packages>` without `--fix` against `<install>/.mise-uv/.venv/lib/python3.*/site-packages` (prefer a project-locked dev env when available).
- **Report & fail closed**: list tool, version, vulnerable package, chain, advisory, and fixed versions. Treat missing locks/envs, skipped packages, or advisory errors as coverage gaps (no all-clear), and send only package names/versions externally.
