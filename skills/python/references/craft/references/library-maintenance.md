# Maintaining a Python Library

Standards for reusable Python packages under `src/<package>/`, paired with [foundation](../../foundation/GUIDE.md).

## Public Surface & Hygiene

### Import safety and API surface

- **Zero import side effects**: Importing `<package>` must never read config, hit the network, create directories, call `os.chdir()`, install signal handlers, configure root logging, or call `httpx2.alias_httpx()`.
- **Explicit API boundary**: Declare `__all__` in `__init__.py` and public modules, ship an empty `src/<package>/py.typed` per PEP 561, and reserve `_` for private state and tiny local plumbing.
- **Fast imports**: Keep top-level `__init__.py` lean for sub-50 ms imports using `lazy import` on current Python, or `__lazy_modules__` and lazy `__getattr__` on `n - 1`.

### Logging, dependencies, and errors

- **Library logging rule**: Attach a single `logging.NullHandler()` to `logging.getLogger(__name__)` at package root without forcing `structlog`, `rich`, or OpenTelemetry SDK on consumers.
- **Minimal lower-bounded dependencies**: Prefer stdlib in libraries and declare lower bounds only like `"<pkg>>=<min>"` without upper major caps except pre-1.0 packages.
- Isolate optional integrations in `[project.optional-dependencies]`.
- **Exception hierarchy**: Expose one base `MyLibError(Exception)` class with narrow subclasses and chain internal causes via `raise MyLibError(...) from err`.

## Versioning & Safe Deprecations

- **Follow SemVer**: Keep additive parameters with defaults, new fields, and bug fixes in minor or patch releases, and reserve major versions for removals, tighter validation, or changed defaults and return types.
- **Static deprecation signals**: Decorate retiring APIs with `@warnings.deprecated("Use new_fn() before 2.0")` per PEP 702 so `ty`, Ruff, and runtime all flag them.
- **Deprecated keyword arguments**: Emit `warnings.warn(..., DeprecationWarning, stacklevel=2)` instead of breaking callers silently in a minor release.
- **Release notes on GitHub**: Publish notes and `Breaking Changes` on GitHub Releases per [release](../../../../git-delivery/references/release/GUIDE.md) instead of maintaining a `CHANGELOG.md`.

## Compatibility & Release Verification

### 1. Test minimum Python

- Qualify the declared lower `requires-python` floor before releasing.

```bash
uv run --isolated --locked --python <min-version> pytest -q
```

### 2. Test lowest dependency floors

- Run resolution against `lowest-direct` in CI and before releases to catch undeclared minimum versions.

```bash
# see python/foundation#uv for preview flags if [tool.uv] omits them
pytest_ini=$(mktemp) && trap 'rm -f "$pytest_ini"' EXIT
UV_LOCKED=0 UV_MALWARE_CHECK=1 uv run --isolated --no-build --resolution lowest-direct --no-dev --with pytest pytest -c "$pytest_ini" --rootdir=. --ignore=tests/claims -q
```

### 3. Verify wheel contents and non-editable runs

- Build the wheel cleanly and inspect its zip listing to confirm `py.typed` is present and tests or caches are absent.
- Export `UV_NO_EDITABLE: "1"` in CI workflow `env:` so both `uv sync` and `uv run` test the built wheel without a separate `cd.yml` wheel smoke script.

```bash
uv build --clear --no-sources
python3 -m zipfile -l dist/*.whl
```

### 4. Configure metadata and Trusted Publishing

- Set SPDX `license`, `license-files = ["LICENSE"]`, `readme = "README.md"`, `requires-python`, and `authors = [{ name = "<holder>" }]` without unverified email addresses.
- Note OIDC Trusted Publishing verifies `github.com/<owner>/<slug>` URLs, `<owner>.github.io/<slug>/`, and **GitHub Statistics**, while a custom `Homepage` stays unverified.

### 5. Publish and retire cleanly

- Publish all artifacts together via `pypa/gh-action-pypi-publish` per [ci-cd](../../../../github/references/ci-cd/GUIDE.md) for PEP 740 Full Provenance.
- Yank broken versions with a reason per PEP 792 instead of deleting files, and archive retired PyPI projects alongside their GitHub repo.

## Documentation

- [PEP 561](https://peps.python.org/pep-0561/)
- [PEP 702](https://peps.python.org/pep-0702/)
- [PEP 740](https://peps.python.org/pep-0740/)
- [PEP 792](https://peps.python.org/pep-0792/)
- [Python Logging for Libraries](https://docs.python.org/3/howto/logging.html#configuring-logging-for-a-library)
