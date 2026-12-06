---
name: pydantic
description: "Typed validation, serialization, and settings boundaries with Pydantic and msgspec."
---

# Pydantic & Typed Boundaries

Validate untrusted external data at boundaries. Keep internal domain objects on stdlib `@dataclass(slots=True, frozen=True)` and static TOML config on `tomllib` (11 ms cold import). Use `msgspec` (0 deps, 18 ms first-use) on measured hot JSON/MsgPack paths, and `pydantic` for rich validation, JSON Schema, FastAPI, and AI tool schemas.

## Workflow

1. **Choose the lightest boundary tool**: add `pydantic` via `uv add pydantic` only when untrusted wire validation or JSON Schema earns its ~156 ms first-use cost. Inspect the installed `pydantic` skill or `.venv/` source for version-specific details.
1. **Encode constraints in types**: use `BaseModel` (`model_config = ConfigDict(extra="forbid")` on inbound write DTOs) and `TypeAdapter` for arbitrary annotated types, preferring `Annotated` / `Field` constraints over custom validators.
1. **Fail-closed service settings**: use `pydantic-settings` `BaseSettings` (`SecretStr` for secrets, no defaults on required secrets, redacted validation output) in long-lived web/worker services. Avoid `pydantic-settings` in short-lived CLIs (~215 ms cold import, so use `os.environ` + `tomllib` instead). Add `env_prefix` only when platform contracts permit (Cloud Run sets `PORT`, and [FastAPI bootstrap](fastapi/references/bootstrap.md) reads unprefixed `DATABASE_URL`, `HOST`, `ENVIRONMENT`). Prefer platform env injection ([cloud-run](../../gcloud/references/cloud-run/GUIDE.md) pins Secret Manager versions) over `GoogleSecretManagerSettingsSource` (lists all secrets and defaults to `latest`).

## Gotchas & Upstream Skill

- **Env var typos are silent**: `extra="forbid"` catches unknown init/dotenv keys, not misspelled OS env vars (`APP_TIMEOUTT` silently keeps the default). Test exact env names.
- **Omit `pydantic.dev` tracking query params**: never append `intent`/`stack`/`harness` from `llms.txt` (leaks task context).
- **Select only `pydantic`** from [pydantic/skills](https://github.com/pydantic/skills) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md) (skip Pydantic AI and Logfire, and see [observability](observability.md)).
- Docs: [Pydantic](https://pydantic.dev/docs/validation/latest/) · [msgspec](https://msgspec.dev/) · [Releases](https://github.com/pydantic/pydantic/releases).
