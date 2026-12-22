# Property Tests & Verification Ladder

Escalate verification depth to match blast radius, keeping Python-native properties running directly against deployed types and code.

## Verification Ladder

| Tier                        | Tools (Project-Local)                                                                                                                                             | Target Scope                                                      |
| :-------------------------- | :---------------------------------------------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| **1. Baseline**             | `ty`, Pydantic, Ruff (`PGH`, `PT`), `pytest` (`pytest-randomly`, `pytest-socket`, `pytest-timeout`), plus opt-in `pytest-cov`, `tach`/`import-linter`, `ast-grep` | Every repository (fast local and PR CI gate).                     |
| **2. Behavioral & Fuzzing** | `hypothesis` (`@given`, `RuleBasedStateMachine`), `schemathesis`, scoped `mutmut`                                                                                 | Parsers, codecs, state transitions, ASGI APIs, core domain logic. |

For pre-code distributed protocol or concurrency design checks, see Quint in [adr-rfc.md](../../../../docs/references/adr-rfc.md).

## Hypothesis & API Fuzzing

Use `hypothesis` as the primary Tier 2 multiplier on parsers, codecs, normalizers, schedulers, and stateful workflows.

```bash
uv add --dev hypothesis
```

### Hypothesis invariants and CI

- **Core invariants**: Assert round-trips such as `decode(encode(x)) == x`, idempotence, metamorphic invariants, and oracle equivalence against a trivial slow reference.
- **CI profile replay**: `CI` activates Hypothesis's derandomized `ci` profile with no deadline, printing `@reproduce_failure(...)` for local replay on the same version before removal.
- **Counterexamples and state**: Promote failures to `@example(...)`, reset mutable state inside each test body because fixtures run once per test, and use `RuleBasedStateMachine` for stateful invariants.
- **Security equivalence**: Generate multi-principal sequences asserting tenant isolation and denial alongside authorized successes to catch deny-all bugs.

### Stateful ASGI fuzzing with Schemathesis

- **In-process OpenAPI fuzzing**: Load Litestar (`"/schema/openapi.json"`) or FastAPI (`"/openapi.json"`) via `schemathesis.openapi.from_asgi(path, app)` on `schemathesis` 4.x.
- **Endpoints and CRUD flows**: Use `@schema.parametrize()` plus `case.call_and_validate()` for endpoint checks, and `schema.as_state_machine()` overriding `before_call` for auth on multi-step CRUD flows.

## Fast Hypothesis Profiles

Hypothesis defaults to `max_examples=100` and `stateful_step_count=50`, which can reach 5,000 rule steps per state machine.

Register tiered profiles once in `tests/conftest.py` so local loops stay sub-second while CI and `HYPOTHESIS_PROFILE=deep` explore deeper.

```python
import os
from hypothesis import settings

settings.register_profile("fast", max_examples=25, stateful_step_count=15, deadline=None)
settings.register_profile("ci", max_examples=75, stateful_step_count=25, derandomize=True, deadline=None)
settings.register_profile("deep", max_examples=300, stateful_step_count=50, deadline=None)
settings.load_profile(os.getenv("HYPOTHESIS_PROFILE", "ci" if os.getenv("CI") else "fast"))
```

- **Drive fast in-process boundaries**: Run `RuleBasedStateMachine` against public Python APIs, in-memory or temp SQLite stores, or ASGI `TestClient`, never cold subprocesses per `@rule`.
- **Use small bounded domains**: Cap collections at `max_size=5` and sample small ID or tenant pools such as `st.sampled_from(["a", "b", "c"])` to trigger collisions faster.
- **Let profiles own budgets**: Avoid hardcoding high `max_examples` in `@settings(...)`, gitignore `.hypothesis/`, and pass `-p no:hypothesispytest` on pure unit loops per [pytest craft](pytest.md).
- **Integrate with `pytest-claims`**: Keep `run_state_machine_as_test` deterministic inside `@claim` functions per [acceptance specs](acceptance.md#3-record-facts-mask-secrets-and-embed-properties).

## Documentation

- [Hypothesis quickstart](https://hypothesis.readthedocs.io/en/latest/quickstart.html)
- [Hypothesis stateful testing](https://hypothesis.readthedocs.io/en/latest/stateful.html)
- [Schemathesis](https://schemathesis.readthedocs.io/)
