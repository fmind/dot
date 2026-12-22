---
name: runbook-postmortem
description: "Write Day-2 operational runbooks, safe cutover plans, SLO alerts, and blameless incident postmortems."
---

# Runbooks, Cutovers & Postmortems

Author Day-2 runbooks, production cutover checklists, and blameless postmortems that an unfamiliar on-call engineer can run under pressure.

Pair executive incident updates with [humanize](../../humanize/SKILL.md) and architecture trade-offs with [adr-rfc](adr-rfc.md).

## Operational Runbooks (`docs/runbooks/<service>.md`)

Keep each runbook scannable in under 2 minutes with verified, copy-pasteable commands.

- **Service card and blast radius**: List owner, escalation path, runtime, region, key dependencies, and dashboard links without committing secrets.
- **User-symptom triggers**: Alert on multi-window SLO burn rates for availability, latency, freshness, or queue lag instead of noisy CPU spikes.
- **Bounded read-only diagnostics first**: Run pinned commands with `--project`, `--context`, time window, and `--limit` using [gcloud](../../gcloud/SKILL.md), [pup](../../cloud-ops/references/pup.md), [kubernetes](../../infra/references/kubernetes/GUIDE.md), or [postgres](../../sql/references/postgres.md).
- **Safe mitigations and minute-scale rollback**: Mitigate impact first with reversible steps like rollback, traffic shift, flag flip, or scale-down, noting N-1 compatibility and verification checks.

## Launch Readiness (Solo PRR)

Run a brief Go/No-Go check before first production traffic or a major cutover.

- **SLOs and alerts**: Confirm availability and latency SLOs wire to burn-rate alerts and trace-correlated JSON logs.
- **Cost ceilings**: Pair 50%, 80%, and 100% billing alerts with hard quotas and caps, such as `max-instances` on GCP, per [finops](../../finops/SKILL.md).
- **Access and secrets**: Keep services private by default with least-privilege runtime identities and version-pinned secrets, such as IAP and Secret Manager on GCP.
- **Probes and rollbacks**: Verify `/health` and `/ready` on the candidate digest, backup restores, and a rehearsed rollback command.

## Cutover & Migration Plans

Run this checklist before a risky rollout, schema migration, or provider cutover.

- **Pre-flight**: Record snapshots, verify rollback permissions, confirm expand-contract N-1 safety without locking DDL, and freeze baseline metrics.
- **Phased steps and abort gates**: Number steps with explicit verification checks like `exit 0`, green SLOs, or [http-probing](../../full-review/references/http-probing.md), plus quantitative abort triggers.
- **Rehearsed rollback**: Write and test exact undo commands on staging or a snapshot before starting.

## Blameless Postmortems (`docs/postmortems/YYYY-MM-DD-<slug>.md`)

Focus strictly on system design, observability, and guardrail gaps, never individual blame.

- **Plain summary first**: Open with 1 to 2 plain sentences on impact, duration, and recovery before placing UTC times and metrics in a table below.
- **UTC timeline**: Log alerts, dashboards, PRs, and decisions chronologically without raw terminal dumps.
- **Root cause and contributing factors**: Explain why the failure happened, why gates or alerts missed it, and what worked well.
- **Bounded follow-ups**: Tag each action item prevent, detect, or mitigate with one owner, issue, and due date, favoring deterministic checks over reminders.

## Boundaries & Review

- **Live incidents**: Preserve evidence first, and never mutate production, rotate keys, or send external ETAs without explicit owner authority.
- **Verify safety**: Confirm every mutating command pairs a pre-check, blast-radius note, post-check, and tested rollback before publishing.

## Documentation

### References

- [Google SRE Workbook: Postmortem Culture](https://sre.google/workbook/postmortem-culture/)
- [Google SRE: Alerting on SLOs](https://sre.google/workbook/alerting-on-slos/)

### Companion skills

- [adr-rfc](adr-rfc.md)
- [humanize](../../humanize/SKILL.md)
- [python/observability](../../python/references/observability.md)
- [full-review](../../full-review/SKILL.md)
