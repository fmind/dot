---
name: runbook-postmortem
description: "Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems."
---

# Runbooks, Cutovers & Postmortems

Author Day-2 operational runbooks, production cutover checklists, and blameless incident postmortems that an unfamiliar on-call engineer can execute under pressure without tribal context. Pair executive incident updates with [humanize](../../humanize/SKILL.md) and architecture trade-offs with [adr-rfc](adr-rfc.md).

## Operational Runbooks (`docs/runbooks/<service>.md`)

Keep each runbook scannable in under 2 minutes with verified, copy-pasteable commands:

- **Service card and blast radius**: Include owner and escalation path, runtime, region, and project, critical upstream and downstream dependencies, and live dashboard or log links (never embed secrets or internal tokens in public repos).
- **User-symptom triggers**: Organize playbooks around user-facing SLO symptoms and multi-window burn-rate alerts (availability, `p95`/`p99` latency, freshness, queue lag) rather than noisy cause alerts like transient CPU spikes.
- **Bounded read-only diagnostics first**: Provide pinned commands (`--project`, `--context`, time window, `--limit`) across [gcloud](../../gcloud/SKILL.md), [pup](../../cloud-ops/references/pup.md), [kubernetes](../../infra/references/kubernetes/GUIDE.md), or [postgres](../../sql/references/postgres.md) to isolate scope and capture evidence before changing state.
- **Safe mitigations and minute-scale rollback**: Mitigate user impact first with exact reversible steps (rollback, traffic shift, feature flag, image pin, worker scale-down), `N-1` compatibility constraints, and post-mitigation verification checks.

## Launch Readiness (Solo PRR)

Run a brief Go/No-Go check before first production traffic or a major cutover:

- **SLOs and alerts**: Availability and latency SLOs exist with wired multi-window burn-rate alerts and trace-correlated JSON logs.
- **Cost ceilings**: Billing alerts (`50%`, `80%`, `100%`) pair with hard quotas, `max-instances`, and query or token caps ([finops](../../finops/SKILL.md)).
- **Access and secrets**: Services default to private IAM or IAP, secrets are version-pinned in Secret Manager, and runtime SAs hold least privilege.
- **Probes and rollbacks**: `/health` and `/ready` pass on the candidate digest, backups restore cleanly, and a minute-scale rollback command is rehearsed.

## Cutover & Migration Plans

Before executing a risky rollout, schema migration, or provider cutover:

- **Pre-flight**: Record backups and snapshots, verify rollback permissions, confirm expand-contract `N-1` safety (expand -> backfill or dual-write -> cutover -> contract without hot table-locking DDL), and freeze a baseline metric snapshot.
- **Phased steps and abort gates**: List numbered steps with explicit verification checks (`exit 0`, SLO green, [http-probing](../../full-review/references/http-probing.md)) and quantitative abort triggers after each phase.
- **Rehearsed rollback**: Write exact undo commands before starting, verified on staging or a snapshot.

## Blameless Postmortems (`docs/postmortems/YYYY-MM-DD-<slug>.md`)

Focus strictly on system design, observability, and guardrail gaps, never individual blame:

- **Plain summary first**: Open with 1 to 2 plain sentences on user impact, duration, and recovery before lifting exact UTC times, services, and metrics into a timeline or technical table below.
- **UTC timeline**: Write a concise chronological log linking alerts, dashboards, PRs, and operator decisions without raw terminal dumps.
- **Root cause and contributing factors**: Explain why the failure occurred, why automated gates or alerts missed or delayed detection, and what worked well.
- **Bounded follow-ups**: Give each action item a type (`prevent`, `detect`, or `mitigate`), single owner, linked issue, and target date, preferring deterministic checks, quotas, timeouts, and circuit breakers over _"be more careful"_ notes.

## Boundaries & Review

- **Live incidents**: Preserve evidence before containment, and never mutate production, rotate keys, or send external comms or ETAs without explicit owner authority.
- **Verify safety**: Confirm every mutating command carries a diagnostic pre-check, blast-radius warning, post-step check, and tested rollback path before publishing.

## Documentation

- [Google SRE Workbook: Postmortem Culture](https://sre.google/workbook/postmortem-culture/)
- [Google SRE: Alerting on SLOs](https://sre.google/workbook/alerting-on-slos/)
- Companion skills: [adr-rfc](adr-rfc.md), [humanize](../../humanize/SKILL.md), [python/observability](../../python/references/observability.md), [full-review](../../full-review/SKILL.md).
