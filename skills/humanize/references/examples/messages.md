---
name: messages
description: "Chat message, email, and status update prose examples."
---

# Message, Email, and Status Examples

Targets: 1 to 2 sentence paragraphs, warm voice, zero em dashes, emojis, middots, or prose backticks (see [collaboration](collaboration.md) for pushback and PRs).

## 1. Chat Message (plus thread reply)

Casual 1:1 (plain prose, no bullets):

> Hi Marc, the staging timeout comes from the old retry cap, not the proxy. I'll bump it to 30s and re-run the suite before lunch.

Structured EN update (opener, 2 to 3 bold bullets, ask, thread detail):

> Hi Claire, our EU search test passed and we're ready for a 3-day parallel run next week.
>
> - **Speed:** 3x faster
> - **Cost:** €1,800 down to €520/month
> - **Compliance:** all contracts stay in Europe
>
> Does Monday work? Full numbers in the thread.

Thread reply:

> 10k-query replay: 140 ms median (was 420 ms), ~2 h/mo upkeep, instant fallback ([Search test](https://example.test/docs/search-test)).

French (`tu`, details in thread):

<!-- typos:off -->

> Hello Thomas, heads-up rapide : je décale la revue sécurité de l'API paiements à demain 16 h.
>
> - **Point bloquant :** contrôle d'accès incomplet sur les webhooks, je valide le patch avant de signer.
> - **Garde-fou :** route coupée hors staging, zéro exposition en prod.
>
> Toujours bon pour jeudi ? Détails en thread.

Réponse en fil :

> Signature vérifiée, mais ID client non recoupé avec le token. Repro ok en staging, patch ~20 lignes ([Revue](https://example.test/docs/revue-paiements)).

<!-- typos:on -->

## 2. Email (EN and FR, and executive alert)

Executive alert (color only first 2 topic leads in HTML, no bottom tech table):

> **Subject:** Approval needed: tonight 20:00 CET patch window
>
> Hi Alice and Marc,
>
> A publicized flaw ([Log4Shell](https://nvd.nist.gov/vuln/detail/cve-2021-44228)) affects three systems. **No signs of breach**, and edge rules have blocked attacks since 10:15 CET.
>
> **Customer impact:** None. Edge WAF is live and 72-hour logs are clean.
>
> **Decision by 18:00 CET:** Approve a **15-minute patch window at 20:00 CET** (staging passed, 5-min rollback).
>
> **Next update:** 21:00 CET. Best, Médéric

Customer follow-up FR (`vous`, neutral warmth, concrete nouns, colored leads):

<!-- typos:off -->

> **Objet :** Suivi facture FAC-2026-042 (8 400 € HT)
>
> Bonjour Claire,
>
> Merci pour nos échanges lors de la revue IA du mois dernier. Notre facture de solde (FAC-2026-042) reste en attente de validation.
>
> **Statut :** le solde de **8 400 € HT** (**10 080 € TTC**) est échu depuis le 14 novembre 2026 (14 jours de retard).
>
> **Action attendue d'ici le 4 décembre :** pouvez-vous déclencher le virement ou confirmer la date prévue ?
>
> Dites-moi si votre comptabilité a besoin du PDF. Bien cordialement, Médéric

<!-- typos:on -->

## 3. Status update & public post

Status update:

> **EU search: on track for Friday cutover.**
>
> - Shadow replay: 140 ms median (was 420 ms), zero regressions.
> - Backups and fallback alerts are live in staging.
>
> **Next step:** Marc to confirm Friday 14:00 CET by Thursday noon.

Public post (concrete claim, zero hook-bait, verified link and credit):

> Moving staging search to one EU node cut median latency from 420 ms to 140 ms at one-third the cost.
>
> Replaying 10,000 anonymized queries caught two ranking regressions before rollout.
>
> Scripts and notes: [search migration repo](https://example.test/docs/search-test), with [@claire-dev](https://example.test/claire-dev).

## 4. Message anti-patterns

| Reject                               | Use instead                                | Why                     |
| :----------------------------------- | :----------------------------------------- | :---------------------- |
| Cold opener (`Approval needed:`)     | Context opener + colored ask               | Abrupt asks feel harsh  |
| Obsequious French filler             | Neutral warmth (`Merci pour nos échanges`) | Natural client tone     |
| Vague pronouns (`Elle s'élève à...`) | Named subject (`le solde`, `la facture`)   | Faster scanning         |
| `<hr>` table on 3-fact reminder      | Inline bold facts                          | Matches weight to ask   |
| Hook-bait (`Unpopular opinion:...`)  | One verified result or observation         | Reads like practitioner |
