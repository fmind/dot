# Channel Examples (Chat, Email, PRs, Docs)

Lead with the takeaway, challenge humbly, link by human name, and skip emojis, em dashes, middots, praise openers, and chronological logs.

## 1. Chat Message & Pushback (plus thread reply)

Structured update (opener, 2 to 3 bold bullets, ask, thread detail):

> Hi Claire, our EU search test passed and we're ready for a 3-day parallel run next week.
>
> - **Speed:** 3x faster
> - **Cost:** €1,800 down to €520/month
> - **Compliance:** all contracts stay in Europe
>
> Does Monday work? Full numbers in the thread.

Humble pushback (~50 words, shared framing, zero low-level flags in main post):

> Hi Alex, let's not expose the internal agent database over direct HTTP.
>
> - **Why:** any compromised agent turn can dump or tamper with the full database.
> - **Safer option:** keep it host-side behind a read-only CLI (no network surface or daemon).
>
> Does that fit your caller needs? Trade-offs are in the thread.

## 2. Email (EN alert & FR client follow-up)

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
> **Next update:** 21:00 CET. Best, Alex

Customer follow-up FR (`vous`, neutral warmth, concrete nouns):

<!-- typos:off -->

> **Objet :** Suivi facture INV-0042 (8 400 € HT)
>
> Bonjour Claire,
>
> Merci pour nos échanges lors de la revue IA du mois dernier. Notre facture de solde (INV-0042) reste en attente de validation.
>
> **Statut :** le solde de **8 400 € HT** (**10 080 € TTC**) est échu depuis 14 jours.
>
> **Action attendue d'ici jeudi :** pouvez-vous déclencher le virement ou confirmer la date prévue ?
>
> Dites-moi si votre comptabilité a besoin du PDF. Bien cordialement, Alex

<!-- typos:on -->

## 3. GitHub PRs & Review Comments

Ask concrete questions instead of lecturing or `"Nit:"` tags:

> Clean scope on the export route. Two questions:
>
> - **Tenant check (blocking):** in [export handler](https://example.test/docs/export-route#L42), what stops calling another workspace ID? Could we wire the workspace member guard with a 403 test?
> - **Factory layer (optional):** do we have a second format queued soon? If not, start with one CSV helper and add an abstraction later?

PR description: lead with 1-sentence `## Summary`, checked `## Verification` bullets (live-verified only), and a bottom `## Technical details` table.

## 4. Executive Briefs, ADRs & READMEs

- **Executive brief**: Title + 1-line lead, titled **Executive summary** card (2 plain paragraphs, human name before IDs), and business impact first.
- **Executive brief closing**: One **Main risk and safeguard** callout, bottom **Technical details** table, and **Sources** (`* Title: link` bullets).
- **ADR**: Follow [adr-rfc](../../../docs/references/adr-rfc.md), opening with 2 plain paragraphs above a 2 to 3 option table highlighting `(Recommended)`.
- **README**: Follow [repository/docs.md](../../../docs/references/repository/docs.md#readme-standard), naming the concrete problem and observable outcomes in plain sentences instead of abstract filler.

## 5. Channel Anti-Patterns

| Reject                               | Use instead                                 | Why                            |
| :----------------------------------- | :------------------------------------------ | :----------------------------- |
| `"I checked X, ran Y..."` trace      | Verdict first, raw trace in thread          | Readers need insight, not logs |
| Flattery opener (`Great PR!...`)     | Factual anchor (`Clean scope on...`)        | No hollow praise               |
| `Nit:` or prescriptive directives    | Question + `(optional)` / `(non-blocking)`  | Challenges without lecturing   |
| Unlabeled gray opener box            | Titled **Executive summary** or **Summary** | Reader knows its role fast     |
| Pipe-separated link strip (`A \| B`) | **Sources** (`* Title: link` bullets)       | Easy to scan and click         |
| Dense 2-column `<= 9pt` prose cards  | Single-column bullets or a clean table      | Tiny columns feel hostile      |
| `<hr>` table on a 3-fact reminder    | Inline bold facts                           | Matches visual weight to ask   |
