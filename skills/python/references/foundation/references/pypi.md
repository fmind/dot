# PyPI Publishing & Package Verification

- **Built-wheel verification**: export `UV_NO_EDITABLE: "1"` in CI workflow `env:` (so both `uv sync` and `uv run` keep the installed wheel active instead of re-syncing back to editable) so the full test suite exercises package data, `py.typed`, and entry points without a separate `cd.yml` wheel smoke script.
- **Verified metadata**: set SPDX `license`, `license-files = ["LICENSE"]`, `readme = "README.md"`, `requires-python`, and `authors = [{ name = "<holder>" }]` (omit `email` unless verified/public on PyPI).
  - OIDC Trusted Publishing verifies `github.com/<owner>/<slug>` (`Repository`, `Changelog`, `Issues`, `Security`) and `<owner>.github.io/<slug>/` plus **GitHub Statistics** (custom `Homepage` stays unverified).
- **Build & PEP 740 provenance**: run `uv build --clear --no-sources` and publish all artifacts together via [ci-cd](../../../../github/references/ci-cd/GUIDE.md) (`pypa/gh-action-pypi-publish`) for Full Provenance.
- **PEP 792 lifecycle**: yank broken versions with a reason instead of deleting files, and archive retired PyPI projects alongside their GitHub repo.
