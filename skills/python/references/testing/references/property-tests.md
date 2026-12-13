# Property Tests & Verification Ladder

Escalate verification depth to match blast radius: Python-native properties run directly against deployed types and code without external model drift.

## Verification Ladder

| Tier                        | Tools (Project-Local)                                                                                                                                                          | Target Scope                                                      |
| :-------------------------- | :----------------------------------------------------------------------------------------------------------------------------------------------------------------------------- | :---------------------------------------------------------------- |
| **1. Baseline**             | `ty`, Pydantic, Ruff (`PGH`, `PT`), `pytest` (`pytest-randomly`, `pytest-socket`, `pytest-timeout`), plus opt-in `pytest-cov`/`diff-cover`, `tach`/`import-linter`, `ast-grep` | Every repository (fast local and PR CI gate).                     |
| **2. Behavioral & Fuzzing** | `hypothesis` (`@given`, `RuleBasedStateMachine`), `schemathesis`, scoped `mutmut`                                                                                              | Parsers, codecs, state transitions, ASGI APIs, core domain logic. |

For pre-code distributed protocol or concurrency design checks, see Quint in [adr-rfc.md](../../../../docs/references/adr-rfc.md).

## Hypothesis & API Fuzzing

Add `hypothesis` (`UV_MALWARE_CHECK=1 uv add --preview-features malware-check --dev hypothesis`) as the primary Tier 2 multiplier on parsers, codecs, normalizers, schedulers, and stateful workflows:

- **Core invariants**: assert round-trips (`decode(encode(x)) == x`), idempotence (`f(f(x)) == f(x)`), metamorphic invariants (reordering preserves outputs), and oracle equivalence against a trivial slow reference.
- **CI profile & state**: `CI` activates Hypothesis's `ci` profile (derandomized, no deadline, prints `@reproduce_failure(...)`; replay locally on the same version, then remove).
  - Promote counterexamples to `@example(...)`, reset mutable state inside each test body (fixtures run once per test, not per example), and use `RuleBasedStateMachine` for multi-step repository/cache/queue invariants.
- **Security & policy equivalence**: generate multi-principal sequences asserting tenant isolation and denial alongside authorized successes (catches deny-all bugs).
- **Stateful ASGI fuzzing (`schemathesis` 4.x)**: test Litestar (`"/schema/openapi.json"`) or FastAPI (`"/openapi.json"`) in-process via `schemathesis.openapi.from_asgi(path, app)`.
  - Use `@schema.parametrize()` + `case.call_and_validate()` for endpoint/500 checks, and `schema.as_state_machine()` (overriding `before_call` for auth) for multi-step CRUD sequences.

## Fast Hypothesis Profiles

Hypothesis defaults to `max_examples=100` and `stateful_step_count=50` (up to 5,000 rule steps per state machine). Register tiered profiles once in `tests/conftest.py` so local loops stay sub-second while PR CI and opt-in `HYPOTHESIS_PROFILE=deep` runs explore deeper:

```python
import os
from hypothesis import settings

settings.register_profile("fast", max_examples=25, stateful_step_count=15, deadline=None)
settings.register_profile("ci", max_examples=75, stateful_step_count=25, derandomize=True, deadline=None)
settings.register_profile("deep", max_examples=300, stateful_step_count=50, deadline=None)
settings.load_profile(os.getenv("HYPOTHESIS_PROFILE", "ci" if os.getenv("CI") else "fast"))
```

- **Drive fast in-process boundaries**: run `RuleBasedStateMachine` directly against public Python APIs, in-memory or temp SQLite stores, or ASGI `TestClient`, never cold subprocesses or containers per `@rule`.
- **Use small bounded domains**: cap collections (`max_size=5`) and pick small key pools (`st.sampled_from(["a", "b", "c"])` for IDs or tenants); compact domains run faster and trigger far more state collisions and cross-tenant bugs.
- **Let profiles own budgets**: avoid hardcoding high `max_examples` in per-test `@settings(...)`, keep `.hypothesis/` local (gitignored) for instant counterexample replay, and pass `-p no:hypothesispytest` on pure unit loops ([pytest craft](pytest.md)).
- **Integrate with `pytest-claims`**: wrap `run_state_machine_as_test(MyMachine)` inside a `@claim` function and call `record(...)` once outside `@rule` so claim specs stay deterministic and free of iteration spam ([acceptance specs](acceptance.md)).

Sources: [Hypothesis](https://hypothesis.readthedocs.io/en/latest/quickstart.html) · [stateful](https://hypothesis.readthedocs.io/en/latest/stateful.html) · [Schemathesis](https://schemathesis.readthedocs.io/).
