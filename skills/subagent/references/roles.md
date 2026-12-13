# Core Reviewer Roles

Global roles inherit permissions and `Output Contract` from `_reviewer_base.md`, extended by `_reviewer.md` (air-gapped) and `_reviewer_web.md` (public web). See [cross-harness-agents](../../agent-harnesses/references/cross-harness-agents.md#permission-limits) for model tiers and permission ceilings.

- `fmind-review-code`: logic bugs, crash and re-run safety, caller fallout, test theater, bloat.
- `fmind-review-design`: state ownership, rollback safety, compatibility, YAGNI/`DELETIONS`, scope parity.
- `fmind-review-security`: attacker dataflow, authz and state bypasses, AI/CI bounds, secrets, privacy and licenses.
- `fmind-review-human`: stakes, signal, skeptical proof, flow, voice, audience safety.
- `fmind-review-visuals`: rendered decks, docs, charts, diagrams (hierarchy, scales, CVD, legibility).
- `fmind-review-uiux`: web UI/UX (task clarity, flows and states, visual craft, WCAG 2.2 AA).
- `fmind-review-project`: lean `AGENTS.md`, governance, skills, local supagents, lanes.
- `fmind-review-factcheck` (`_reviewer_web`): live primary URL/version checks and FinOps math.
