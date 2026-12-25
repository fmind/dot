# Backlog Workflow

Turn verified findings into deduplicated, prioritized, acyclic issue drafts.

Stay read-only until creation is authorized, and never leak private paths, credentials, customer data, or internal details into public repos.

## Workflow

### 1. Start from verified proof

- Keep partial scans or unreachable services as evidence gaps, and run [smoke](../../../../engineering/references/smoke.md) or relevant gates first if incomplete.

### 2. Map existing issues and edges

- Read open and closed candidates plus `blockedBy` and `blocking` by root cause, not title.

### 3. Filter

- Tag `verified-finding` or `trend-opportunity` (proven fit only).
- Drop duplicates, unverified claims, churn, and previously rejected scope.

### 4. Draft and gate

- Format per the [draft contract](#draft-contract) with area, priority, and effort labels, `blocked-by`/`blocking` edges, and evidence class.
- Rank by impact and urgency, then stop for approval.

### 5. Create, link, and verify

- Refresh issues and labels before writing, create nodes before [dependency edges](#dependency-edges), and retry only missing steps.
- Read back every body, label set, and edge.

## Draft contract

Give every draft a stable local ID and this Markdown body:

```markdown
## Problem

State the current verified gap and its impact.

## Proposal

Describe the smallest complete root-cause solution.

## Acceptance criteria

- [ ] Define directly verifiable outcomes.

## Evidence and references

- Cite repository paths, commands, exact-head CI, authorized runtime observations, or public primary sources.

## Boundaries

Name excluded mutations, proof levels, complexity, spend, and runtime scope.

## Validation

- List focused checks and the complete repository-owned gate.
```

## Dependency edges

- Use native flags (`gh` 2.94+) and inspect existing edges first (`blockedBy` and `blocking` return `{nodes, totalCount}` objects, not flat lists).
- Skip existing edges before linking, then verify both `blockedBy` and `blocking`.

```bash
gh issue view <number> -R <owner>/<repo> --json blockedBy,blocking
gh issue edit <blocked> -R <owner>/<repo> --add-blocked-by <prerequisite>
# or on creation:
gh issue create -R <owner>/<repo> --title '<title>' --body-file body.md --blocked-by <prerequisite>
```
