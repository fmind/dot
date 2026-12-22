---
name: pydantic
description: "Typed validation, serialization, and settings boundaries with Pydantic and msgspec."
---

# Pydantic & Typed Boundaries

Validate untrusted external data at boundaries, choosing the lightest tool from [library-floor](craft/references/library-floor.md).

## Workflow

### 1. Choose the lightest boundary tool

- **Internal and static config**: Keep domain objects on `@dataclass(slots=True, frozen=True)` and static TOML on `tomllib`.
- **Hot wire paths**: Use `msgspec` (0 deps, fast) on measured hot JSON or MsgPack paths.
- **Rich validation**: Add `pydantic` only when untrusted wire validation, JSON Schema, FastAPI, or AI tool schemas earn its startup cost.
- **Version-specific details**: Inspect the installed `pydantic` skill or `.venv/` source before coding.

```bash
uv add pydantic
```

### 2. Encode constraints in types

- **Strict inbound DTOs**: Use `BaseModel` with `model_config = ConfigDict(extra="forbid")` on inbound write DTOs, and `TypeAdapter` for arbitrary annotated types.
- **Declarative rules**: Prefer `Annotated` and `Field` constraints over custom validators.

### 3. Fail-closed service settings

- **Service-only `BaseSettings`**: Use `pydantic-settings` with `SecretStr`, no defaults on required secrets, and redacted validation output in long-lived services.
- **Skip in CLIs**: Avoid `pydantic-settings` in short-lived CLIs because of its slow cold import, using `os.environ` plus `tomllib` instead.
- **Platform `env_prefix` compatibility**: Add `env_prefix` only when platform contracts allow, since Cloud Run sets `PORT` and [FastAPI bootstrap](fastapi/references/bootstrap.md) reads unprefixed `DATABASE_URL`, `HOST`, and `ENVIRONMENT`.
- **Avoid `GoogleSecretManagerSettingsSource`**: Prefer platform env injection pinning Secret Manager versions per [cloud-run](../../gcloud/references/cloud-run/GUIDE.md), since `GoogleSecretManagerSettingsSource` lists all secrets and defaults to `latest`.

## Gotchas

- **Env var typos are silent**: `extra="forbid"` catches unknown init or dotenv keys, not misspelled OS env vars such as `APP_TIMEOUTT`, so test exact env names.
- **Omit `pydantic.dev` tracking query params**: Never append `intent`, `stack`, or `harness` from `llms.txt` because they leak task context.
- **Select only `pydantic` upstream**: Pick only `pydantic` from [pydantic/skills](https://github.com/pydantic/skills) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md), skipping Pydantic AI and Logfire per [observability](observability.md).

## Documentation

- [Pydantic](https://pydantic.dev/docs/validation/latest/)
- [Pydantic releases](https://github.com/pydantic/pydantic/releases)
- [msgspec](https://msgspec.dev/)
