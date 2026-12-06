# Django Bootstrap

## Decide Before Scaffolding

- **Target stable releases (`6.1.3+`)**: pick the latest stable Django `6.1.x` release (or current LTS when constrained) and stable Python. Let `uv.lock` pin patches and exclude pre-releases.
- **Match recipes to series**: built-in CSP, template partials, and `django.tasks` require Django `6.0+`, while `MAILERS`, fetch modes, and mail/CSP checks require `6.1+` (use LTS equivalents on older series).
- **Match DB to production**: use SQLite for small/local prototypes, and use PostgreSQL in dev and CI when Postgres semantics, concurrency, or extensions matter.
- **Settle `AUTH_USER_MODEL` before first migration**: subclass `AbstractUser` upfront if user identity may evolve.
- **Start with core Django**: start with templates, forms, and admin first. Add APIs, task workers, caches, object storage, or frontend toolchains only when needed.
- **Drop packages Django 6 replaced**: use `SECURE_CSP` (over `django-csp`), `{% partialdef %}` (over `django-template-partials`), and `django.tasks` (over `django-tasks`). Pair `django.tasks` with a real backend like `django-tasks-db` in production since built-in backends are dev-only.
- **Preferred add-ons once earned**: `whitenoise` (directly after `SecurityMiddleware`), `model-bakery` (repeated fixtures), `django-debug-toolbar` (dev only). Ignore CLI/settings-only packages (`granian`, `whitenoise`) under `[tool.deptry.per_rule_ignores]` `DEP002`.

## Create the Baseline

```bash
uv init --app --no-package --vcs none --python <supported-python-major.minor> --description "<description>" <slug>
cd <slug>
UV_MALWARE_CHECK=1 uv add --preview-features malware-check "Django~=<stable-major.minor>.0" "granian>=2.8.9"
UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev deptry django-stubs pytest pytest-cov pytest-django pytest-randomly pytest-socket pytest-timeout ruff "ty>=1.1.0" validate-pyproject
uv run django-admin startproject config .
uv run python manage.py startapp <domain>
```

Delete `main.py`, replace `<domain>/tests.py` with `<domain>/tests/test_*.py` (pytest skips `tests.py`), strip generated boilerplate/unused imports, and run `uv run ruff check --fix . && uv run ruff format .`. Keep `config/` to settings, root URLs, and WSGI/ASGI, and put logic in domain apps (not `core`/`utils`).

Adapt [pyproject.toml.template](../../foundation/templates/pyproject.toml.template) and [mise.toml](../../foundation/templates/mise.toml):

- Set `[tool.uv] package = false` (drop `[build-system]`), add Ruff `DJ` rules, and add `"**/migrations/**" = ["RUF012"]` under `[tool.ruff.lint.per-file-ignores]` (generated migrations use mutable class-attribute lists).
- Configure `[tool.deptry] known_first_party = ["config", "<domain>"]` and `extend_exclude = [".*/tests/"]` (prevents `DEP004` when nested app tests import `pytest`).
- In `[tool.pytest]`, set `DJANGO_SETTINGS_MODULE = "config.settings"` and point `testpaths` at app packages (avoids empty-`testpaths` error under `filterwarnings = ["error"]`).
- In `[tool.coverage.run]`, point `source` at app packages and add `omit = ["*/migrations/*", "*/tests/*"]` so migrations and tests do not skew coverage.

## Harden the Generated Project

- **Deployment checklist**: default `DEBUG` off and configure `SECRET_KEY`, `ALLOWED_HOSTS`, static, and media per the [deployment checklist](https://docs.djangoproject.com/en/stable/howto/deployment/checklist/), using an ignored `.env` + `.env.example`.
- **Topology-matched security & mail**: set HTTPS, secure cookies, trusted origins, forwarding headers, proxy trust, and `MAILERS` (`EMAIL_*` is deprecated and the console backend fails `check --deploy` with `mail.E001`).
- **Fail-closed defaults**: enable `LoginRequiredMiddleware` (marking public views `@login_not_required`) and `ContentSecurityPolicyMiddleware` with `SECURE_CSP` (`django.utils.csp.CSP`). Include `django.template.context_processors.csp` when using `CSP.NONCE` to avoid `security.W027`, and note that nonces render lazily only when a template accesses `csp_nonce`.
- **Explicit relation fetching**: pass explicit fields to `select_related()` / `prefetch_related()` or `Model.objects.all().fetch_mode(models.FETCH_PEERS)` (bare `select_related()` is deprecated). Use `Model.objects.all().fetch_mode(models.FETCH_RAISE)` in regression tests to fail unintended queries with `FieldFetchBlocked`.

## Canonical Tasks

Wire into `check:local` (passing non-secret prod-like env vars to `--deploy`):

```bash
uv run --locked python manage.py check --fail-level WARNING
uv run --locked python manage.py makemigrations --check --dry-run
uv run --locked python manage.py check --deploy --fail-level WARNING
```

Add `[tasks.dev]` (`uv run --locked python manage.py runserver`) when needed. Make `build` emit collected static assets + OCI image rather than a wheel.
