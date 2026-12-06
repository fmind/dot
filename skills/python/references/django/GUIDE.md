---
name: django
description: "Build Django applications with ORM, admin, authentication, Granian serving, and native testing."
---

# Django

Choose Django when integrated ORM, migrations, forms, templates, auth, and admin shrink the total system. Otherwise, [foundation](../foundation/GUIDE.md) owns general packages, [argparse](../argparse/GUIDE.md) owns CLIs, and [FastAPI](../fastapi/GUIDE.md) owns async API services.

## Workflow

1. **Inspect the contract**: check installed Django version, settings, URLs, apps, migrations, database, and deploy target before editing. Read [bootstrap](references/bootstrap.md) for new apps.
1. **Build styles deliberately**: keep existing asset pipelines. For standalone Tailwind, follow [tailwind](../../../web-frontend/references/tailwind.md) and compile CSS before `collectstatic` (no CDN).
1. **Keep Django plain and sync**: prefer thin views and functions. Add signals, custom middleware, managers, service layers, or async views only with measured need.
1. **Serve with Granian**: run `granian --interface wsgi --host 0.0.0.0 --port "${PORT:-8080}" config.wsgi:application` (never gunicorn, and keep `granian[reload]` in `--dev` only). Granian defaults to `127.0.0.1:8000`, ignores Cloud Run's `PORT` unless passed or set via `GRANIAN_HOST`/`GRANIAN_PORT`, and drains in-flight requests on `SIGTERM` (verified on `granian>=2.8.9` + Django `6.1`).
1. **Verify**:

```bash
uv run --locked python manage.py check --fail-level WARNING
uv run --locked python manage.py makemigrations --check --dry-run
uv run --locked pytest -q <focused-test-path>
mise run check && mise run test
```

## Gotchas

- **Async transactions**: ORM transactions remain sync-only. Wrap transactional work in `sync_to_async()`, disable `CONN_MAX_AGE` under ASGI in favor of DB backend pooling, and never set `DJANGO_ALLOW_ASYNC_UNSAFE`.
- **`django-stubs` + `ty`**: add `django-stubs` (`dev`) so `Model.objects` resolves. Declare reverse relations under `if TYPE_CHECKING:` (`from django.db.models.fields.related_descriptors import RelatedManager` -> `comments: RelatedManager[Comment]`). `django-stubs 6.1.2` declares `fetch_mode` on `QuerySet` only (not `Manager`), so call `Model.objects.all().fetch_mode(...)` instead of `Model.objects.fetch_mode(...)`.
- **Translations & Stripe webhooks**: validate `.po` catalogs with `polib` (`check:locales`) before compiling `.mo` files into container images. Test Stripe webhooks locally via pinned `stripe listen --forward-to` and verify webhook signatures against raw `request.body` with idempotency keys.

## Documentation

- [Django docs](https://docs.djangoproject.com/en/stable/) · [releases](https://docs.djangoproject.com/en/stable/releases/) · Companions: [bootstrap](../../../github/references/bootstrap.md), [foundation](../foundation/GUIDE.md), [containerize](../../../infra/references/containerize/GUIDE.md), [cloud-run](../../../gcloud/references/cloud-run/GUIDE.md), [code-security](../../../code-security/references/code-review/GUIDE.md).
