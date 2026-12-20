---
name: pydantic
description: "Typed validation, serialization, and settings boundaries with Pydantic and msgspec."
---

# Pydantic & Typed Boundaries

Validate untrusted external data at boundaries. Keep internal domain objects on stdlib `@dataclass(slots=True, frozen=True)` and static TOML config on `tomllib` (11 ms cold import). Use `msgspec` (0 deps, 18 ms first-use) on measured hot JSON or MsgPack paths, and `pydantic` for rich validation, JSON Schema, FastAPI, and AI tool schemas.

## Workflow

### 1. Choose the lightest boundary tool

- Add `pydantic` via `UV_MALWARE_CHECK=1 uv add --preview-features malware-check pydantic` only when untrusted wire validation or JSON Schema earns its ~156 ms first-use cost.
- Inspect the installed `pydantic` skill or `.venv/` source for version-specific details.

### 2. Encode constraints in types

- Use `BaseModel` (`model_config = ConfigDict(extra="forbid")` on inbound write DTOs) and `TypeAdapter` for arbitrary annotated types.
- Prefer `Annotated` and `Field` constraints over custom validators.

### 3. Fail-closed service settings

- Use `pydantic-settings` `BaseSettings` (`SecretStr` for secrets, no defaults on required secrets, redacted validation output) in long-lived web and worker services.
- Avoid `pydantic-settings` in short-lived CLIs (~215 ms cold import, use `os.environ` plus `tomllib` instead).
- Add `env_prefix` only when platform contracts permit (Cloud Run sets `PORT`, and [FastAPI bootstrap](fastapi/references/bootstrap.md) reads unprefixed `DATABASE_URL`, `HOST`, `ENVIRONMENT`), and prefer platform env injection ([cloud-run](../../gcloud/references/cloud-run/GUIDE.md) pins Secret Manager versions) over `GoogleSecretManagerSettingsSource` (lists all secrets and defaults to `latest`).

## Gotchas

- **Env var typos are silent**: `extra="forbid"` catches unknown init or dotenv keys, not misspelled OS env vars (`APP_TIMEOUTT` silently keeps the default), so test exact env names.
- **Omit `pydantic.dev` tracking query params**: Never append `intent`, `stack`, or `harness` from `llms.txt` because they leak task context.
- **Select only `pydantic` upstream**: Pick only `pydantic` from [pydantic/skills](https://github.com/pydantic/skills) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md), skipping Pydantic AI and Logfire (see [observability](observability.md)).

## Documentation

- [Pydantic](https://pydantic.dev/docs/validation/latest/) ([releases](https://github.com/pydantic/pydantic/releases))
- [msgspec](https://msgspec.dev/)
