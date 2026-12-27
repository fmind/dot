---
name: collaboration
description: "Teammate updates, humble pushback, and GitHub PR prose examples."
---

# Teammate Updates, Pushback, and GitHub PR Examples

Targets: lead with the takeaway, challenge humbly, link by human name, skip emojis, em dashes, praise openers, and chronological logs.

## 1. Team Chat Pushback (plus thread reply)

~50 words, shared framing, zero low-level flags or modes in the main post:

> Hi Alex, let's not expose the internal agent database over direct HTTP.
>
> - **Why:** any compromised agent turn can dump or tamper with the full database.
> - **Safer option:** keep it host-side behind a read-only CLI (no network surface or daemon).
>
> Does that fit your caller needs? Trade-offs are in the thread.

Thread reply:

> Direct HTTP adds network isolation, tokens, and lifecycle upkeep. A host CLI emits JSON behind 0600 permissions ([boundary notes](https://example.test/docs/host-isolation)).

## 2. GitHub PR Review Comment

Ask concrete questions instead of lecturing or `"Nit:"` tags:

> Clean scope on the export route. Two questions:
>
> - **Tenant check (blocking):** in [export handler](https://example.test/docs/export-route#L42), what stops calling another workspace ID? Could we wire [workspace member guard](https://example.test/docs/auth-guards) with a 403 test?
>
>   ```python
>   @router.get("/workspaces/{workspace_id}/export")
>   async def export_report(workspace_id: str, user: User = Depends(require_workspace_member)):
>   ```
>
> - **Factory layer (optional):** do we have a second format queued soon? If not, start with one CSV helper and add [factory abstraction](https://example.test/docs/export-factory) later?

## 3. Pull Request Description (summary, checklist, and bottom table)

> ## Summary
>
> Wires up EU search in Belgium for next week's 3-day shadow test (zero user impact).
>
> ## Verification
>
> - [x] 10k staging queries: 140 ms median (was 420 ms), zero errors.
> - [x] Timeout fallback, unit, and lint checks pass.
>
> ## Technical details
>
> | Area    | Change                                            |
> | :------ | :------------------------------------------------ |
> | Service | Qdrant adapter in search-gateway (`europe-west1`) |

## 4. Investigation Takeaway and Peer Trade-Off Ask

Investigation share-out (plain prose, trace in thread):

> Hi Sam, the cache spike isn't a memory leak. Tuesday's deploy started writing full payloads instead of IDs, growing Redis 4x.
>
> I'll revert to IDs this afternoon and watch tonight's run. Anything downstream needing full payloads? Diff and graph are in the thread.

Peer trade-off ask:

> Hi Lea, quick call on the PDF export timeout before I code it.
>
> - **Async queue (my lean):** removes timeouts and simplifies retries, adding a small status poll.
> - **Raise timeout to 60s:** ships today, still hits gateway limits on large reports.
>
> Does async fit your timeline, or am I missing a simpler option?

## 5. Polite Pushback on Unreviewed AI Output

Kind, specific, zero blame (~50 words, works in chat or PR comments):

> Hi Alex, this draft reads like raw agent output and is tough to review as written.
>
> Could you trim it to the core decision and check the key details first? I have sent a few like this myself, and I am happy to review once you have done a quick pass.

## 6. Collaboration anti-patterns

| Reject                               | Use instead                                | Why                               |
| :----------------------------------- | :----------------------------------------- | :-------------------------------- |
| `"I checked X, ran Y..."` trace      | Verdict first, raw trace in thread         | Need insight, not history         |
| 3 bold bullets on a 1-point update   | 1 to 2 plain paragraphs                    | Natural peer tone                 |
| Verbose pushback (`I would hold...`) | `Let's not...` + caller check (~50w)       | Shared ownership                  |
| Flattery opener (`Great PR!...`)     | Brief factual anchor (`Clean scope on...`) | No hollow praise                  |
| Diff recap or unrun `[x]`            | Outcome summary + live-verified checks     | Respects reviewer trust           |
| Bare `routes/export.py:42`           | Human link (`[export handler](...)`)       | One-click jump to code            |
| `Nit:` or prescriptive directives    | Question + `(optional)` / `(non-blocking)` | Challenges without lecturing      |
| Accepting or shaming raw AI output   | Kind ask to trim and review first          | Protects attention and team trust |
