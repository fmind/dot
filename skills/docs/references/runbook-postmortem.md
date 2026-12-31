---
name: runbook-postmortem
description: "Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems."
---

# Runbooks, Cutovers & Postmortems

Author scannable operational docs with verified commands and minute-scale rollback.

Pair executive incident updates with [humanize](../../humanize/SKILL.md) and trade-offs with [adr-rfc](adr-rfc.md).

## Operational runbooks (`docs/runbooks/<service>.md`)

- **Service card**: List owner, escalation path, runtime, region, dependencies, and dashboard links with zero secrets.
- **SLO triggers**: Alert on multi-window burn rates (availability, latency, freshness, queue lag) per [gcloud/production-hardening](../../gcloud/references/production-hardening.md).
- **Read-only diagnostics first**: Pin `--project`, time window, and `--limit` via [gcloud](../../gcloud/SKILL.md) or [postgres](../../sql/references/postgres.md).
- **Minute-scale mitigations**: Lead with reversible rollback, traffic shift, flag flip, or scale-down, noting N-1 safety and verification checks.

## Solo launch readiness (PRR)

- **Telemetry and caps**: Verify burn-rate alerts, structured JSON logs, and 50/80/100% billing alerts paired with hard quotas (`max-instances`) per [finops](../../estimate/references/finops.md).
- **Access and rollback**: Confirm private-by-default IAM, pinned secrets, `/health` and `/ready` on the candidate digest, backup restores, and a tested rollback.

## Cutover & migration plans

- **Pre-flight and abort gates**: Capture snapshots and confirm N-1 expand-contract safety without locking DDL.
- **Numbered checks**: Number each step with `exit 0` or [http-probing](../../engineering/references/http-probing.md) checks plus abort triggers.
- **Rehearsed undo**: Test exact rollback commands on staging or a snapshot before starting.

## Blameless postmortems (`docs/postmortems/YYYY-MM-DD-<slug>.md`)

- **Plain summary first**: Lead with 1 to 2 plain sentences on impact, duration, and recovery above a UTC timeline table (no raw terminal dumps).
- **Gaps and actions**: Name why gates missed the failure and tag actions `prevent`, `detect`, or `mitigate` with owner, issue, and due date.
- **Checks over prose**: Prefer deterministic checks over human reminders.

## Boundaries

- **Live incidents**: Preserve evidence first, and never mutate production, rotate keys, or send external ETAs without explicit owner authority.
- **Mutating commands**: Pair every mutating step with a pre-check, blast-radius note, post-check, and tested rollback.
