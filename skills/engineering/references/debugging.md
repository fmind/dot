---
name: debugging
description: "Run root-cause debugging across single and multi-component failures before patching, with a 3-strike architecture gate."
---

# Systematic Debugging

Never patch symptoms or guess under pressure. Complete root-cause investigation before proposing or applying any code fix.

## Four-phase workflow

### 1. Investigate root cause

- Read full error messages, exit codes, and stack traces without skipping warnings.
- Build a minimal reliable reproducer, and gather more data instead of guessing when reproduction is flaky.
- Inspect recent diffs, config changes, dependency updates, and environment drift, tracing bad values backward to their originating caller.

### 2. Isolate multi-component boundaries

- When failures cross layers (CI -> build -> deploy, or API -> service -> database), instrument inputs, outputs, and env propagation at every boundary in one diagnostic run.
- Locate the exact failing hop from live evidence before editing any component.

### 3. Compare against working patterns

- Diff the failing path against a working sibling or reference implementation completely rather than skimming, surfacing every unstated precondition or config gap.

### 4. Hypothesize, fix minimally, and freeze

- State one falsifiable root-cause hypothesis and test one change at a time.
- Lock the root cause with a failing-first regression test ([go/testing](../../go/references/testing.md) or [python/testing](../../python/references/testing.md)), fix the source, and remove temporary instrumentation.

## 3-strike architecture gate

- If 3 targeted fix attempts fail or each fix triggers a new failure elsewhere, stop patching.
- Summarize the verified evidence and challenge the underlying ownership boundary, state model, or architecture instead of adding a fourth workaround.

Method ideas adapted from [obra/superpowers](https://github.com/obra/superpowers) (MIT), no text copied.
