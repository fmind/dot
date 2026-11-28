---
name: terms-review
description: "Review ToS, GDPR/EU AI Act, SPDX licenses, and DPAs for intended use."
---

# Terms, Privacy & License Review

Assess whether an intended use of a product, model, dataset, or library fits its governing terms and regulatory constraints. Deliver a dated, clause-backed decision; never treat silence as permission or present the review as legal advice. [project-license](../../github/references/project-license/GUIDE.md) owns choosing a repository license.

## Workflow

1. **Define context**: record product, exact version/artifact, plan/tier, entities, jurisdictions, scale, data flows, and policy/regulatory requirements (ignore badges/marketing).
1. **Collect primary texts**: inspect signed agreements and incorporated docs (ToS, SPDX license, DPA, subprocessors, model/dataset cards) with URL/ID and effective date; resolve consumer/API/enterprise precedence and mark missing texts `Unresolved`.
1. **Audit clauses**: check commercial/API/scraping/export/sanctions rights, EU DSM Art. 4 TDM opt-out, upstream weight/dataset provenance, and the GDPR, EU AI Act, and SPDX checklists below alongside technical verification.
1. **Verify & deliver**: apply risk-gated review per [subagent](../../subagent/SKILL.md) on external or commercial findings, then report a dated verdict (`Supported`, `Conditional`, `Not supported`, `Unresolved`), clause evidence table (`Requirement | Document & Clause | Finding | Status | Action`), ranked blockers, counsel/vendor questions, re-review triggers, and closing `Sources` with effective dates.

## GDPR, DPIA & Data Residency Checklist

- **Role & notices**: identify Controller vs Processor (Art. 28), Art. 6 basis, Art. 9 special categories, and Arts. 13–14 notices.
- **DPA & subprocessors**: verify signed DPA for the exact tier, subprocessor list, change-notice window, and objection right.
- **Residency & transfers**: verify EU/EEA storage _and_ inference/logging residency, or valid transfer tool (adequacy, EU-US DPF, or EU SCCs + TIA).
- **ZDR & retention**: confirm contractual Zero Data Retention (ZDR) and no-training on prompts/abuse logs, matching runtime endpoints, plus Art. 5 minimization and retention caps across internal vector DBs, caches, and logs.
- **Rights & breach**: verify Arts. 12–22 rights (including erasure from embeddings, caches, and logs), Art. 22 automated-decision safeguards (human intervention/contestation), Art. 35 DPIA triggers, `<=72h` breach SLA (Art. 33), and deletion timeline.

## EU AI Act (2024/1689, amended by 2026/1744)

Check Art. 2 territorial scope (including non-EU providers whose outputs are used in the EU) and Art. 25 provider triggers (rebranding, substantial modification, or repurposing into high-risk). Regulation (EU) 2026/1744 (Digital Omnibus on AI, in force 27 Jul 2026) kept prohibitions (Feb 2025), GPAI (Aug 2025), and Art. 50 transparency (Aug 2026) active while deferring Annex III high-risk systems to **2 Dec 2027** and Annex I product-embedded systems to **2 Aug 2028**.

- **Prohibited (Art. 5)** (`Not supported`: block): subliminal/deceptive manipulation, vulnerability exploitation, social scoring, predictive policing by profiling, facial scraping, workplace/school emotion inference, sensitive-attribute biometric categorization, live public remote biometric ID.
- **High-Risk (Annex I & III)**: safety components (Annex I); biometrics, critical infra, education, HR, credit/essential services, law enforcement, migration, justice. Provider: conformity, QMS, data governance, logs, oversight. Deployer (Art. 26): oversight competence, >=6-mo logs, worker notice, FRIA (Art. 27), Art. 73 incident reporting.
- **Limited (Art. 50)**: chatbots, synthetic media/deepfakes, emotion/biometric categorization. Provider: machine-readable AI marking/watermarking. Deployer: user and deepfake/public-interest text disclosure.
- **Minimal**: spam filters, autocomplete, internal search (voluntary codes; GDPR/IP still apply).
- **GPAI (Art. 53/55)**: foundation models (systemic risk >$10^{25}$ FLOPs): docs, copyright/TDM policy, training summary; check fine-tuning provider trigger.

## SPDX Code, Weight & Dataset Matrix

- **Permissive** (`MIT`, `Apache-2.0`, `BSD-2/3-Clause`): keep notices (`Apache-2.0`: patent grant + `NOTICE`).
- **Weak copyleft** (`MPL-2.0`, `LGPL-2.1/3.0`): disclose file/library edits; check relinking and transitive deps.
- **Strong/network copyleft** (`GPL-2.0/3.0`, `AGPL-3.0`): derivative / SaaS (`AGPL`) source release; flag direct and transitive taint.
- **Source-available** (`BSL-1.1`, `SSPL-1.0`, `Elastic-2.0`, Commons Clause): not OSI; check hosted, consulting, and redistribution bans.
- **Weights & data** (Llama/Gemma/Rail; `CC-BY/SA/NC-4.0`, `CDLA-Permissive-2.0`): check provenance, MAU caps, AUP, distillation/synthetic bans, `SA`, `NC`.

## Boundaries & Documentation

- **Analysis only & privacy**: accepting terms, buying, or contacting vendors needs separate approval; keep contract/client details out of public searches and shared fixtures.
- [SPDX](https://spdx.org/licenses/) · [OSI](https://opensource.org/licenses) · [GDPR (2016/679)](https://eur-lex.europa.eu/eli/reg/2016/679/oj/eng) · [EU AI Act (2024/1689)](https://eur-lex.europa.eu/eli/reg/2024/1689/oj/eng) · [Digital Omnibus on AI (2026/1744)](https://eur-lex.europa.eu/eli/reg/2026/1744/oj) · Companions: [project-license](../../github/references/project-license/GUIDE.md), [code-security](code-review/GUIDE.md), [full-review](../../full-review/SKILL.md#proof-ladder).
