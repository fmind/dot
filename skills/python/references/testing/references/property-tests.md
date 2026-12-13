# Property Tests & Verification Ladder

Escalate verification depth to match blast radius: Python-native properties run directly against deployed types and code without external model drift.

## Verification Ladder

| Tier                        | Tools (Project-Local)                                                                                                                                                             | Target Scope                                                      |
| :-------------------------- | :-------------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| **1. Baseline**             | `ty`, Pydantic, Ruff (`PT`, `TID251`), `pytest` (`pytest-randomly`, `pytest-socket`, `pytest-timeout`), plus opt-in `pytest-cov`/`diff-cover`, `tach`/`import-linter`, `ast-grep` | Every repository (fast local and PR CI gate).                     |
| **2. Behavioral & Fuzzing** | `hypothesis` (`@given`, `RuleBasedStateMachine`), `schemathesis`, scoped `mutmut`                                                                                                 | Parsers, codecs, state transitions, ASGI APIs, core domain logic. |

For pre-code distributed protocol or concurrency design checks, see Quint in [adr-rfc.md](../../../../docs/references/adr-rfc.md).

## Hypothesis & API Fuzzing

Add `hypothesis` (`UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev hypothesis`) as the primary Tier 2 multiplier on parsers, codecs, normalizers, schedulers, and stateful workflows:

- **Core invariants**: assert round-trips (`decode(encode(x)) == x`), idempotence (`f(f(x)) == f(x)`), metamorphic invariants (reordering preserves outputs), and oracle equivalence against a trivial slow reference.
- **CI profile & state**: `CI` activates Hypothesis's `ci` profile (derandomized, no deadline, prints `@reproduce_failure(...)`; replay locally on the same version, then remove).
  - Promote counterexamples to `@example(...)`, reset mutable state inside each test body (fixtures run once per test, not per example), and use `RuleBasedStateMachine` for multi-step repository/cache/queue invariants.
- **Security & policy equivalence**: generate multi-principal sequences asserting tenant isolation and denial alongside authorized successes (catches deny-all bugs).
- **Stateful ASGI fuzzing (`schemathesis` 4.x)**: test Litestar (`"/schema/openapi.json"`) or FastAPI (`"/openapi.json"`) in-process via `schemathesis.openapi.from_asgi(path, app)`.
  - Use `@schema.parametrize()` + `case.call_and_validate()` for endpoint/500 checks, and `schema.as_state_machine()` (overriding `before_call` for auth) for multi-step CRUD sequences.

Sources: [Hypothesis](https://hypothesis.readthedocs.io/en/latest/quickstart.html) · [stateful](https://hypothesis.readthedocs.io/en/latest/stateful.html) · [Schemathesis](https://schemathesis.readthedocs.io/).
