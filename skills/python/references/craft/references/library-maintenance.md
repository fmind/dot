# Maintaining a Python Library

Standards for reusable Python packages (`src/<package>/`) consumed by other projects. Pair with [foundation](../../foundation/GUIDE.md) and [PyPI publishing](../../foundation/references/pypi.md).

## Public Surface & Hygiene

- **Zero side effects on import**: importing `<package>` must never read config files, touch the network, create directories, call `os.chdir()`, install signal handlers, configure root logging, or call `httpx2.alias_httpx()`.
- **Explicit API boundary**: declare `__all__` in `__init__.py` and public modules, reserve `_` for private class state and non-domain local plumbing (never prefixing cohesive domain helpers indiscriminately), ship an empty `src/<package>/py.typed` (PEP 561), and keep top-level `__init__.py` lean so `import <package>` stays sub-50 ms (`lazy import` on `3.15+` or `__lazy_modules__` / lazy `__getattr__` for `3.14` compatibility).
- **Library logging rule**: use stdlib `logging.getLogger(__name__)` with a single `NullHandler()` at package root. Never force `structlog`, `rich`, or OpenTelemetry SDK on library consumers.
- **Minimal, un-capped dependencies**: prefer Python stdlib inside libraries. When a runtime dependency is truly needed, declare only lower bounds (`"httpx2>=2.18.1"`, never `<3` unless broken, except pre-1.0 packages) and put optional integrations behind `[project.optional-dependencies]`.
- **Exception hierarchy**: expose one package base exception (`class MyLibError(Exception)`) and narrow subclasses with structured attributes, chaining internal causes via `raise MyLibError(...) from err`.

## Versioning & Safe Deprecations

- **Follow SemVer**: additive parameters with defaults, new fields, and bug fixes stay minor/patch. Removing symbols, tightening input validation, or changing defaults/return types requires a major version.
- **Signal deprecations statically and at runtime**: decorate retiring APIs with stdlib `@warnings.deprecated("Use new_fn(); removed in 2.0")` (PEP 702, understood by `ty` and Ruff).
  - Emit `warnings.warn(..., DeprecationWarning, stacklevel=2)` for deprecated keyword arguments and never break callers silently across a minor release.
- **Release notes on GitHub**: publish user-facing release notes and explicit `Breaking Changes` on GitHub Releases (per [release](../../../../git-delivery/references/release/GUIDE.md)) instead of duplicating a `CHANGELOG.md`.

## Compatibility & Release Verification

1. **Test minimum Python**: qualify the declared lower `requires-python` floor (`uv run --isolated --locked --python 3.14 pytest -q`).
1. **Test lowest dependency floors**: catch undeclared minimum versions in CI and before releases:
   ```bash
   UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --no-build --resolution lowest-direct --no-dev --with pytest pytest -c /dev/null --ignore=tests/claims -q  # add --preview-features malware-check if [tool.uv] omits it
   ```
1. **Verify wheel contents & non-editable runs**: build with `uv build --clear --no-sources`, inspect the wheel listing (`python3 -m zipfile -l dist/*.whl` to confirm `py.typed` is included and tests/caches are absent), and test against the built wheel in CI with `UV_NO_EDITABLE: "1"` per [PyPI publishing](../../foundation/references/pypi.md).
1. **Publish & retire cleanly**: release via OIDC Trusted Publishing with PEP 740 attestations. Yank broken versions with a reason (PEP 792) instead of deleting files.

Sources: [PEP 561](https://peps.python.org/pep-0561/) · [PEP 702](https://peps.python.org/pep-0702/) · [PEP 740](https://peps.python.org/pep-0740/) · [PEP 792](https://peps.python.org/pep-0792/) · [Python Logging for Libraries](https://docs.python.org/3/howto/logging.html#configuring-logging-for-a-library).
