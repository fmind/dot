---
name: django
description: "Build Django applications with ORM, admin, authentication, Granian serving, and native testing."
---

# Django

Choose Django when integrated ORM, migrations, forms, templates, auth, and admin shrink the total system.

Otherwise, [foundation](../foundation/GUIDE.md) owns general packages, [argparse](../argparse/GUIDE.md) owns CLIs, and [FastAPI](../fastapi/GUIDE.md) owns async API services.

## Workflow

### 1. Inspect the existing contract

- Check the installed Django version, settings, URLs, apps, migrations, database, and deploy target before editing.
- Follow [bootstrap](references/bootstrap.md) for new apps.

### 2. Build styles deliberately

- Keep existing asset pipelines when present.
- For standalone Tailwind, follow [tailwind](../../../web-frontend/references/tailwind.md) and compile CSS before `collectstatic` (never load from a CDN).

### 3. Keep Django plain and synchronous

- Prefer thin views and plain functions.
- Add signals, custom middleware, custom managers, service layers, or async views only with measured need.

### 4. Serve with Granian

- Serve WSGI with Granian rather than gunicorn, keeping `granian[reload]` in `--dev` only.
- Note Granian defaults to `127.0.0.1:8000`, requires explicit `PORT` or `GRANIAN_PORT` on Cloud Run, and drains requests cleanly on `SIGTERM`.

```bash
granian --interface wsgi --host 0.0.0.0 --port "${PORT:-8080}" config.wsgi:application
```

### 5. Verify checks, migrations, and tests

- Run Django system checks, migration drift checks, focused tests, and full repo gates.

```bash
uv run --locked python manage.py check --fail-level WARNING
uv run --locked python manage.py makemigrations --check --dry-run
uv run --locked pytest -q <focused-test-path>
mise run check && mise run test
```

## Gotchas

### ORM and typing

- **Async transactions**: ORM transactions remain sync-only, so wrap transactional work in `sync_to_async()`, disable `CONN_MAX_AGE` under ASGI in favor of DB backend pooling, and never set `DJANGO_ALLOW_ASYNC_UNSAFE`.
- **`django-stubs>=6.1.3` plus `ty>=1.1.0`**: `ty 1.1+` built-in Django inference requires `django-stubs>=6.1.3` (not `django-types`).
- **Stub typing quirks**: Declare reverse relations under `if TYPE_CHECKING:` (`RelatedManager[Comment]`), and call `Model.objects.all().fetch_mode(...)` since `fetch_mode` stays QuerySet-only in `6.1.3`.

### Locales and webhooks

- **Translations**: Validate `.po` catalogs with `polib` (`check:locales`) before compiling `.mo` files into container images.
- **Stripe webhooks**: Test locally via pinned `stripe listen --forward-to` and verify signatures against raw `request.body` with idempotency keys.

## Documentation

- [Django docs](https://docs.djangoproject.com/en/stable/)
- [Django releases](https://docs.djangoproject.com/en/stable/releases/)
- Companion skills: [bootstrap](../../../github/references/bootstrap.md), [foundation](../foundation/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), [code-security](../../../code-security/references/code-review/GUIDE.md).
