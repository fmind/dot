---
name: pydantic
description: "Typed validation, serialization, and settings boundaries with Pydantic and msgspec."
---

# Pydantic & Typed Boundaries

Validate untrusted external data at boundaries, picking the lightest tool from [craft](craft.md#stdlib-first-decision-matrix).

## Workflow

### 1. Choose the lightest boundary tool

- Keep domain objects on `@dataclass(slots=True, frozen=True)` and static TOML on `tomllib`.
- Use `msgspec` (zero deps, fast) on measured hot JSON or MsgPack paths.
- Add `pydantic` only when wire validation, JSON Schema, FastAPI, or AI tool schemas earn its startup cost.
- Inspect the installed wheel skill or `.venv/` source before coding.

### 2. Encode constraints and fail-closed settings

- Use `BaseModel` with `ConfigDict(extra="forbid")` on inbound write DTOs.
- Prefer `TypeAdapter` for arbitrary annotated types, and `Annotated` or `Field` over custom validators.
- Use `pydantic-settings` with `SecretStr`, no defaults on required secrets, and redacted errors only in long-lived services.
- Skip `pydantic-settings` in CLIs because of slow cold import, using `os.environ` plus `tomllib` instead.
- Add `env_prefix` only when platform contracts allow, since Cloud Run sets `PORT` and [FastAPI](fastapi/GUIDE.md) reads unprefixed `DATABASE_URL`, `HOST`, and `ENVIRONMENT`.
- Avoid `GoogleSecretManagerSettingsSource` because it lists all secrets and defaults to `latest`.
- Prefer platform env injection pinning Secret Manager versions per [cloud-run](../../gcloud/references/cloud-run/GUIDE.md).

## Gotchas

- **Env var typos are silent**: `extra="forbid"` catches unknown init or dotenv keys, not misspelled OS env vars such as `APP_TIMEOUTT`, so test exact env names.
- **Omit `pydantic.dev` tracking query params**: Never append `intent`, `stack`, or `harness` from `llms.txt` because they leak task context.
- **Select only `pydantic` upstream**: Pick only `pydantic` from [pydantic/skills](https://github.com/pydantic/skills) per [vendor-skills](../../agent-harnesses/references/vendor-skills.md), skipping Pydantic AI and Logfire.
