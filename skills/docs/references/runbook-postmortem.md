---
name: runbook-postmortem
description: "Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems."
---

# Runbooks, Cutovers & Postmortems

Author scannable operational docs with verified commands and minute-scale rollback.

Pair executive incident updates with [humanize](../../humanize/SKILL.md) and trade-offs with [adr-rfc](adr-rfc.md).

## Operational Runbooks (`docs/runbooks/<service>.md`)

- **Service card**: List owner, escalation path, runtime, region, dependencies, and dashboard links with zero secrets.
- **SLO triggers**: Alert on multi-window burn rates (availability, latency, freshness, queue lag) per [python/observability](../../python/references/observability.md) or [go/observability](../../go/references/observability.md).
- **Read-only diagnostics first**: Pin `--project`, `--context`, time window, and `--limit` via [gcloud](../../gcloud/SKILL.md), [pup](../../cloud-ops/references/saas-ops.md#datadog), [kubernetes](../../infra/references/kubernetes.md), or [postgres](../../sql/references/postgres.md).
- **Minute-scale mitigations**: Lead with reversible rollback, traffic shift, flag flip, or scale-down, noting N-1 safety and verification checks.

## Solo Launch Readiness (PRR)

- **Telemetry and caps**: Verify burn-rate alerts, trace-correlated JSON logs, and 50/80/100% billing alerts paired with hard quotas (`max-instances`) per [finops](../../estimate/references/finops.md).
- **Access and rollback**: Confirm private-by-default IAM, pinned secrets, `/health` and `/ready` on the candidate digest, backup restores, and a tested rollback.

## Cutover & Migration Plans

- **Pre-flight and abort gates**: Capture snapshots and confirm N-1 expand-contract safety without locking DDL.
- Number each step with `exit 0` or [http-probing](../../engineering/references/http-probing.md) checks plus abort triggers.
- **Rehearsed undo**: Test exact rollback commands on staging or a snapshot before starting.

## Blameless Postmortems (`docs/postmortems/YYYY-MM-DD-<slug>.md`)

- **Plain summary first**: Lead with 1 to 2 plain sentences on impact, duration, and recovery above a UTC timeline table (no raw terminal dumps).
- **Gaps and actions**: Name why gates missed the failure and tag actions `prevent`, `detect`, or `mitigate` with owner, issue, and due date.
- Prefer deterministic checks over reminders.

## Boundaries

- **Live incidents**: Preserve evidence first, and never mutate production, rotate keys, or send external ETAs without explicit owner authority.
- **Mutating commands**: Pair every mutating step with a pre-check, blast-radius note, post-check, and tested rollback.
