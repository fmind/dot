# Team Pushback and GitHub PR Examples

Calibrated targets for peer technical disagreement in Chat and GitHub PR reviews: humble, direct, collaborative, link-rich, zero emojis, zero em dashes, zero AI praise openers, and zero mechanical lecturing.

## 1. Team Chat Pushback (plus thread reply)

Keep the main post around `50` words using shared team framing (`Let's not...`, `Does that fit your caller needs?`), 2 tight bold bullets, and **zero low-level implementation details** (`0600`, sockets, flags) in the main post:

> Hi Alex, let's not expose the internal agent database over direct HTTP.
>
> - **Why:** without host isolation, any compromised agent turn can dump or tamper with the full database.
> - **Safer option:** keep the database host-side behind a read-only CLI (zero network surface, zero extra daemon).
>
> Does that fit your caller needs? Trade-offs are in the thread.

Thread reply (put permissions, protocols, and links here):

> Direct HTTP requires network isolation, auth tokens, and lifecycle upkeep to stay safe. A read-only host CLI gives callers structured JSON output while keeping SQLite behind 0600 host permissions ([security boundary notes](https://example.test/docs/host-isolation)).

## 2. GitHub PR Review Comment

Challenge humbly through concrete questions instead of lecturing ("I know better") or mechanical `"Nit:"` tags. Replace raw `path:line` dumps with clickable human names pointing to the code, helper, tool, or doc, and show a short concrete code snippet when it clarifies the fix:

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

## 4. Collaboration Anti-Patterns

| Reject                                            | Use instead                                           | Why                                 |
| :------------------------------------------------ | :---------------------------------------------------- | :---------------------------------- |
| `I would hold off on...` (verbose Chat pushback)  | Shared `Let's not...` + caller check (`~50` words)    | Avoids throwing the problem back    |
| `(or a 0600 Unix socket)` in main Chat post       | Move sockets, perms, and flags to thread reply        | Keeps main Chat scannable           |
| `Great PR! Love how clean...` (AI praise opener)  | Brief factual anchor (`Clean scope on...`)            | Avoids hollow flattery              |
| File-by-file `git diff` recap or unrun `[x]` box  | Outcome summary + only live-verified checks           | Respects reviewer time and trust    |
| `routes/export.py:42` as bare text in PR comment  | Human name + clickable link (`[export handler](...)`) | Sends readers straight to code/docs |
| `Nit:` or prescriptive `Let's drop this` PR lines | Humble question + `(optional)` / `(non-blocking)`     | Challenges without lecturing        |
| Mechanical PR bullets with zero fix hint          | Short 2-line code example when concrete               | Speeds up agreement                 |
