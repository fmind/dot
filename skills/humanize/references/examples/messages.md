# Message, Email, and Status Examples

Calibrated targets: 1 to 2 sentence paragraphs, warm human voice, zero em dashes, zero emojis (even in team Chat), zero middot strips, and zero prose backticks. For teammate Chat pushback and GitHub PRs, see [collaboration](collaboration.md).

## 1. Chat Message (plus thread reply)

Casual 1:1 colleague ping (use plain 1 to 2 paragraph prose and skip bullets whenever a single thought is clearer):

> Hi Marc, I checked the staging logs and the timeout comes from the old retry cap, not the proxy. I'll bump it to 30s and re-run the suite before lunch.

Structured update in English (1-line opener, 2 to 3 crisp bold-led bullets, 1-line ask, details in thread):

> Hi Claire, our EU search test passed and we are ready for a 3-day parallel run next week.
>
> - **Speed:** 3x faster than current search
> - **Cost:** drops from €1,800 to €520/month
> - **Compliance:** all contracts stay in Europe
>
> Does Monday work? Full numbers in the thread.

Thread reply:

> 10k-query replay: 140 ms median (was 420 ms), ~2 h/mo upkeep, instant fallback ([Search test](https://example.test/docs/search-test)).

French (`tu`, short, structured, 2 crisp bold-led bullets, zero emojis, details in thread):

<!-- typos:off -->

> Hello Thomas, heads-up rapide : je décale la revue sécurité de l'API paiements à demain 16 h.
>
> - **Point bloquant :** contrôle d'accès incomplet sur les webhooks, je valide le correctif avant de signer.
> - **Garde-fou :** la route reste coupée hors staging, zéro exposition en prod.
>
> C'est toujours bon de ton côté pour jeudi ? Infos techniques en thread.

Réponse en fil :

> Signature vérifiée, mais ID client non recoupé avec le token. Repro ok en staging, patch ~20 lignes ([Revue](https://example.test/docs/revue-paiements)).

<!-- typos:on -->

## 2. Email (EN and FR, and executive alert)

Executive alert (context + human name, color only on the first 2 topic leads in HTML, plain bold `Next update`, and zero mechanics or bottom technical table). Link the advisory cleanly instead:

> **Subject:** Approval needed: tonight 20:00 CET patch window
>
> Hi Alice and Marc,
>
> A publicized flaw ([Log4Shell](https://nvd.nist.gov/vuln/detail/CVE-2021-44228)) puts three systems (portal, billing, gateway) at risk. **We see no signs of breach**, and edge rules have blocked attacks since 10:15 CET.
>
> **Customer impact today:** None. Edge WAF is live and 72-hour logs are clean.
>
> **Decision needed by 18:00 CET:** Approve a **15-minute window tonight at 20:00 CET** for the permanent patch (staging passed, 5-minute rollback).
>
> **Next update:** Confirmation at 21:00 CET.
>
> Best, Médéric

Customer follow-up EN (warm opener, colored leads, separate offer, no `<hr>` table):

> **Subject:** Pending final invoice INV-2026-042 (€8,400)
>
> Hi Claire, thanks again for last month's AI review. Invoice INV-2026-042 is still open, and I wanted to check in case it stalled.
>
> **Payment status:** **€8,400** was due Nov 14 (14 days past due).
>
> **Action needed by Dec 4:** Please settle the invoice or share the transfer date.
>
> Let me know if finance needs the PDF resent.
>
> Best, Médéric

Customer follow-up FR (`vous`, polite neutral warmth, concrete subjects, colored leads, no table):

<!-- typos:off -->

> **Objet :** Suivi facture de solde FAC-2026-042 (8 400 € HT)
>
> Bonjour Claire,
>
> Merci encore pour nos échanges lors de la revue d'architecture IA le mois dernier. Je vois que notre facture de solde (FAC-2026-042) reste en attente, et je souhaitais m'assurer qu'elle n'est pas bloquée en validation.
>
> **Statut du règlement :** le solde de **8 400 € HT** (**10 080 € TTC**) est arrivé à échéance le 14 novembre 2026 (14 jours de retard).
>
> **Action attendue d'ici le 4 décembre :** pourriez-vous déclencher le virement ou m'indiquer la date de règlement prévue ?
>
> Dites-moi si votre comptabilité a besoin du PDF à nouveau ou d'une mise à jour du bon de commande.
>
> Bien cordialement, Médéric

<!-- typos:on -->

## 3. Status Update & Public Post

Status update:

> **European search: on track for Friday switchover.**
>
> - Shadow replay hit 140 ms median (was 420 ms), zero regressions.
> - Backups and fallback alerts are live in staging.
>
> **Next step:** Marc to confirm Friday 14:00 CET cutover by Thursday noon.

Public post (social, newsletter, or release announcement: concrete claim first, zero hook-bait, zero internal names, verified link and credit):

> We moved our staging search benchmark to a single EU node and cut median query latency from 420 ms to 140 ms at roughly one-third the monthly cost.
>
> The biggest win was not the engine swap itself. Replaying 10,000 anonymized production queries caught two ranking regressions before any user saw them.
>
> Full benchmark scripts and setup notes are in the [search migration repo](https://example.test/docs/search-test), built with [@claire-dev](https://example.test/claire-dev).

## 4. Message Anti-Patterns

<!-- typos:off -->

| Reject                                                        | Use instead                                                     | Why                       |
| :------------------------------------------------------------ | :-------------------------------------------------------------- | :------------------------ |
| Cold opener (`Approval needed:`)                              | Context opener + colored ask                                    | Abrupt asks feel harsh    |
| Fake intimacy or obsequious French filler                     | Polite neutral warmth (`Merci encore...`, `Bien cordialement,`) | Keeps client tone natural |
| Vague pronouns (`Elle s'élève à 8 400 €`)                     | Name subject (`le solde`, `la facture`)                         | Direct nouns scan faster  |
| Long flat Chat walls or any emoji                             | Short plain ping or 2 bold bullets, zero emojis                 | Scannable and human       |
| `<hr>` table on 3-fact reminder                               | Inline bold facts                                               | Matches weight to ask     |
| Hook-bait openers (`Unpopular opinion:`, `Here's the thing:`) | Lead with one concrete observation or verified result           | Reads like a practitioner |

<!-- typos:on -->
