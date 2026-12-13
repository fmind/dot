---
name: terms-review
description: "Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use."
---

# Terms, Privacy & License Review

Assess whether an intended use of a product, model, dataset, or library fits its governing terms and regulatory constraints. Deliver a dated, clause-backed decision, never treat silence as permission, and never present the review as legal advice. [project-license](../../github/references/project-license/GUIDE.md) owns choosing a repository license.

## Workflow

### 1. Define context and collect primary texts

- Record product, exact version or artifact, plan or tier, entities, jurisdictions, scale, data flows, and policy or regulatory requirements, ignoring badges and marketing pages.
- Inspect signed agreements and incorporated docs (ToS, SPDX license, DPA, subprocessors, model and dataset cards) with URL or ID and effective date. Resolve consumer, API, and enterprise precedence and mark missing texts `Unresolved`.

### 2. Audit clauses against checklists

- Check commercial, API, scraping, export, and sanctions rights, EU DSM Art. 4 TDM opt-out, upstream weight and dataset provenance, and the GDPR, EU AI Act, and SPDX checklists below alongside technical verification.

### 3. Verify and deliver a dated verdict

- Apply risk-gated review per [subagent](../../subagent/SKILL.md) on external or commercial findings.
- Report a dated verdict (`Supported`, `Conditional`, `Not supported`, `Unresolved`) and a clause evidence table (`Requirement | Document & Clause | Finding | Status | Action`).
- Include ranked blockers, counsel and vendor questions, re-review triggers, and closing `Sources` with effective dates.

## GDPR, DPIA & Data Residency Checklist

- **Role, DPA, and subprocessors**: Confirm Controller vs Processor (Art. 28), Art. 6 and 9 basis, Arts. 13 to 14 notices, signed tier-specific DPA, subprocessor list, and change-notice or objection window.
- **Residency, ZDR, and rights**: Verify EU/EEA storage _and_ inference and logging residency (or adequacy, EU-US DPF, or SCCs plus TIA), plus contractual ZDR and no-training matching runtime endpoints. Check Art. 5 minimization and retention caps (including vector DBs, caches, and logs), Arts. 12 to 22 erasure and human contestation, Art. 35 DPIA triggers, and `<=72h` breach SLA (Art. 33).

## EU AI Act (2024/1689, amended by 2026/1744)

Check Art. 2 territorial scope (non-EU providers whose outputs are used in the EU) and Art. 25 provider triggers (rebranding, substantial modification, high-risk repurposing). Regulation (EU) 2026/1744 (in force 27 Jul 2026) kept prohibitions (Feb 2025), GPAI (Aug 2025), and Art. 50 transparency (Aug 2026) active while deferring Annex III high-risk to **2 Dec 2027** and Annex I product-embedded systems to **2 Aug 2028**.

- **Prohibited (Art. 5, `Not supported`)**: Manipulation, vulnerability exploitation, social scoring, profiling policing, facial scraping, workplace or school emotion inference, sensitive biometric categorization, live public remote biometric ID.
- **High-Risk (Annex I & III)**: Covers safety components, biometrics, critical infra, education, HR, credit and essential services, law enforcement, migration, and justice. Provider obligations cover conformity, QMS, data governance, logs, and oversight. Deployer obligations (Art. 26) cover oversight, >= 6-month logs, worker notice, FRIA (Art. 27), and Art. 73 incident reporting.
- **Limited (Art. 50) and GPAI (Art. 53/55)**: AI watermarking and disclosure apply to chatbots and synthetic media. GPAI (> $10^{25}$ FLOPs systemic risk) requires docs, copyright and TDM policy, training summary, and fine-tuning provider check. Minimal-risk tools still require GDPR and IP checks.

## SPDX Code, Weight & Dataset Matrix

- **Permissive** (`MIT`, `Apache-2.0`, `BSD-2/3-Clause`): Keep notices (`Apache-2.0` adds patent grant and `NOTICE`).
- **Copyleft**: Weak copyleft (`MPL-2.0`, `LGPL-2.1/3.0`) requires file or library edit disclosure and relinking checks. Strong and network copyleft (`GPL-2.0/3.0`, `AGPL-3.0`) triggers derivative or SaaS source release (check transitive taint).
- **Source-available and weights/data** (`BSL-1.1`, `SSPL-1.0`, `Elastic-2.0`, Commons Clause, Llama/Gemma/Rail, `CC-BY/SA/NC-4.0`, `CDLA-Permissive-2.0`): Non-OSI licenses, so check hosted, consulting, redistribution, and distillation bans, MAU caps, AUP, `SA`, and `NC`.

## Boundaries & Documentation

- **Analysis only and privacy**: Accepting terms, buying, or contacting vendors requires separate approval, and contract or client details stay out of public searches and shared fixtures.
- [SPDX](https://spdx.org/licenses/)
- [OSI](https://opensource.org/licenses)
- [GDPR (2016/679)](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng)
- [EU AI Act (2024/1689)](https://eur-lex.europa.eu/eli/reg/2024/1689/oj/eng)
- [Digital Omnibus on AI (2026/1744)](https://eur-lex.europa.eu/eli/reg/2026/1744/oj)
- Companion skills: [project-license](../../github/references/project-license/GUIDE.md), [code-security](code-review/GUIDE.md), [full-review](../../full-review/SKILL.md#proof-ladder).
