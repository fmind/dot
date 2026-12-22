# Brain Framework CLI & Loop Operations

Command boundaries and loop controls for [bf](../SKILL.md).

## Read-Only vs Mutating Commands

- **Strictly read-only**: `status`, `events`, `logs`, `timers list`, `intent list|show`, `state show`, `state kv get`, `review`, `read`, `query`, `check`, and `schema`.
- **Mutating (loops or file writes)**: `init`, `build`, `ingest`, `run` (`--group`), `pause`, `resume`, `state reset|prune|kv set|kv del`, `timers cancel`, `intent propose|approve|reject|prune`, `view export`, `emit` (`--at`/`--in`/`--id`), and `watch`.
- **Execution gate**: Preview mutating commands with `--dry-run` and execute only with authority.

## Loop Diagnostics and Controls

```bash
# read-only loop diagnostics:
bf status --loops -f text       # optional: --group GROUP (includes backoff_until, skips)
bf review --due -f text         # list open {: due=YYYY-MM-DD} tasks (default 30d, or 'all')
bf state show <loop> -f text    # O(1) state lookup
bf logs <loop> --since 24h --errors -f text
bf timers list -f text          # pending one-shot timers (cancel: bf timers cancel ID)
bf intent list -f text          # pending SHA-256-sealed action intents
bf state kv get --loop <loop> [key] -f text   # private 0600 KV store (--loop defaults to BF_LOOP inside loop runs)

# mutating loop controls and exports (run only with authority):
bf view export <view> <dest> --dry-run   # standalone scrubbed, indexed projection
bf run <loop> --dry-run
bf run --failed
bf pause <loop> --for 2h
bf resume <loop>
bf emit <kind> --data '{"id":"..."}' --dedupe   # add --in/--at/--id for one-shot timers
```
