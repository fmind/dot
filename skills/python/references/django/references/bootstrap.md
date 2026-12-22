# Django Bootstrap

## Decide Before Scaffolding

### Release series and database

- **Target stable releases**: Pick the latest stable Django release or current LTS when constrained, letting `uv.lock` pin patches and exclude pre-releases.
- **Match recipes to series**: Verify built-in CSP, template partials, `django.tasks`, `MAILERS`, and fetch modes against the locked Django version.
- **Match DB to production**: Use SQLite for small local prototypes, and use PostgreSQL in dev and CI when Postgres semantics, concurrency, or extensions matter.

### Apps and built-ins

- **Settle `AUTH_USER_MODEL` early**: Subclass `AbstractUser` before the first migration if user identity may evolve.
- **Start with core Django**: Begin with templates, forms, and admin before adding APIs, workers, caches, object storage, or frontend toolchains.
- **Drop replaced packages**: Use `SECURE_CSP` over `django-csp`, `{% partialdef %}` over `django-template-partials`, and built-in `django.tasks` paired with a production backend like `django-tasks-db`.
- **Preferred add-ons once earned**: Add `whitenoise` right after `SecurityMiddleware`, `model-bakery` for repeated fixtures, and `django-debug-toolbar` in dev only.

## Create the Baseline

```bash
uv init --app --no-package --vcs none --python <supported-python-major.minor> --description "<description>" <slug>
cd <slug>
uv add Django granian
uv add --dev django-stubs pytest pytest-claims pytest-django pytest-randomly pytest-socket pytest-timeout ruff ty
uv run django-admin startproject config .
uv run python manage.py startapp <domain>
```

- Delete `main.py`, replace `<domain>/tests.py` with `<domain>/tests/test_*.py` because pytest skips `tests.py`, and strip generated boilerplate.
- Keep `config/` to settings, root URLs, and WSGI/ASGI, putting business logic in domain apps instead of `core` or `utils`.

```bash
uv run ruff check --fix . && uv run ruff format .
```

Adapt [pyproject.toml.template](../../foundation/templates/pyproject.toml.template) and [mise.toml](../../foundation/templates/mise.toml):

- Set `[tool.uv] package = false`, drop `[build-system]`, and append Ruff `"DJ"` to `[tool.ruff.lint] extend-select`.
- Set `[tool.ruff.lint.flake8-self] extend-ignore-names = ["_meta", "_default_manager"]` and ignore `["D100", "D101", "RUF012"]` under `"**/migrations/**"`.
- Set `DJANGO_SETTINGS_MODULE = "config.settings"` in `[tool.pytest]` and point `testpaths` at app packages to avoid empty-`testpaths` errors under `filterwarnings = ["error"]`.

## Harden the Generated Project

### Deployment and security

- **Deployment checklist**: Default `DEBUG` off and configure `SECRET_KEY`, `ALLOWED_HOSTS`, static, and media per the [deployment checklist](https://docs.djangoproject.com/en/stable/howto/deployment/checklist/) with an ignored `.env` and `.env.example`.
- **Topology-matched security and mail**: Set HTTPS, secure cookies, trusted origins, proxy headers, and `MAILERS` since `EMAIL_*` is deprecated and the console backend fails `check --deploy` with `mail.E001`.
- **Fail-closed middleware**: Enable `LoginRequiredMiddleware` with `@login_not_required` on public views and `ContentSecurityPolicyMiddleware` with `SECURE_CSP` via `django.utils.csp.CSP`.
- **CSP nonce context processor**: Include `django.template.context_processors.csp` when using `CSP.NONCE` to avoid `security.W027`, knowing nonces render lazily when templates access `csp_nonce`.

### Relation fetching

- **Explicit relations**: Pass explicit fields to `select_related()` or `prefetch_related()`, or call `Model.objects.all().fetch_mode(models.FETCH_PEERS)` since bare `select_related()` is deprecated.
- **Guard regression tests**: Use `Model.objects.all().fetch_mode(models.FETCH_RAISE)` in tests to fail unintended queries with `FieldFetchBlocked`.

## Canonical Tasks

Wire these into `check`, passing non-secret prod-like env vars to `--deploy`:

```bash
uv run --locked python manage.py check --fail-level WARNING
uv run --locked python manage.py makemigrations --check --dry-run
uv run --locked python manage.py check --deploy --fail-level WARNING
# optional [tasks.dev] server:
uv run --locked python manage.py runserver
```

Make `build` emit collected static assets plus the OCI image rather than a wheel.
