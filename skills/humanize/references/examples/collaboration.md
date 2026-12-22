# Teammate Updates, Pushback, and GitHub PR Examples

Calibrated targets for everyday peer communication in Chat and GitHub PRs: lead with the takeaway, challenge humbly, link by human name, match structure to weight, and skip emojis, em dashes, AI praise openers, and chronological investigation logs.

## 1. Team Chat Pushback (plus thread reply)

Keep the main post around 50 words using shared team framing (`Let's not...`, `Does that fit your caller needs?`), 2 tight bold bullets, and **zero low-level implementation details** (`0600`, sockets, flags) in the main post:

> Hi Alex, let's not expose the internal agent database over direct HTTP.
>
> - **Why:** without host isolation, any compromised agent turn can dump or tamper with the full database.
> - **Safer option:** keep the database host-side behind a read-only CLI (zero network surface, zero extra daemon).
>
> Does that fit your caller needs? Trade-offs are in the thread.

Thread reply (put permissions, protocols, and links here):

> Direct HTTP requires network isolation, auth tokens, and lifecycle upkeep to stay safe. A read-only host CLI gives callers structured JSON output while keeping SQLite behind 0600 host permissions per the [security boundary notes](https://example.test/docs/host-isolation).

## 2. GitHub PR Review Comment

Challenge humbly through concrete questions instead of lecturing or mechanical `"Nit:"` tags, linking human names to code or docs with a short snippet when it clarifies the fix:

> Clean scope on the export route. Two quick questions before we ship:
>
> - **Tenant check (blocking):** in the [export handler](https://example.test/docs/export-route#L42), what stops a signed-in user from calling another workspace ID? Could we wire in the [workspace member guard](https://example.test/docs/auth-guards) and add a 403 test?
>
>   ```python
>   @router.get("/workspaces/{workspace_id}/export")
>   async def export_report(workspace_id: str, user: User = Depends(require_workspace_member)):
>   ```
>
> - **Factory layer (optional):** do we have a second export format queued soon? If not, could we start with a single CSV helper and add the [factory abstraction](https://example.test/docs/export-factory) only when a second backend lands?
>
> Rest of the PR looks clean.

## 3. Pull Request Description (summary, checklist, and bottom table)

> ## Summary
>
> Wires up European search in Belgium for next week's 3-day shadow test with zero user impact.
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

Investigation share-out (plain 2-paragraph prose, no forced bullets, raw trace parked in thread):

> Hi Sam, good news on the cache spike: it's not a memory leak. The batch job started writing full payloads instead of IDs after Tuesday's deploy, so Redis grew 4x in two days.
>
> I'll switch it back to IDs this afternoon and watch tonight's run. Anything downstream relying on the full payload in Redis? Diff and memory graph are in the thread.

Peer trade-off ask (concise options, clear lean, genuine question):

> Hi Lea, quick architecture call on the PDF export timeout before I code it.
>
> - **Async queue (my lean):** eliminates timeouts and makes retries easy, at the cost of a small status poll in the UI.
> - **Raise timeout to 60s:** ships today, but large exports will still hit gateway limits as reports grow.
>
> Does the async path fit your frontend timeline, or am I missing a simpler option?

## 5. Collaboration anti-patterns

| Reject                                          | Use instead                                       | Why                                 |
| :---------------------------------------------- | :------------------------------------------------ | :---------------------------------- |
| `"I checked X, ran Y, then saw Z..."` trace     | Lead with verdict and put raw trace in thread     | Teammates need insight, not history |
| Forcing 3 bold bullets onto a 1-point update    | 1 to 2 short plain paragraphs when clearer        | Sounds like a colleague, not a bot  |
| `I would hold off on...` (verbose pushback)     | Shared `Let's not...` + caller check (~50 words)  | Avoids throwing the problem back    |
| `Great PR! Love how clean...` (flattery opener) | Brief factual anchor (`Clean scope on...`)        | Avoids hollow praise                |
| File-by-file `git diff` recap or unrun `[x]`    | Outcome summary + only live-verified checks       | Respects reviewer time and trust    |
| Bare `routes/export.py:42` in PR comment        | Clickable human link (`[export handler](...)`)    | Sends readers straight to code      |
| `Nit:` or prescriptive `Let's drop this` lines  | Humble question + `(optional)` / `(non-blocking)` | Challenges without lecturing        |
