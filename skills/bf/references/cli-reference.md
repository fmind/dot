# Brain Framework CLI & Loop Operations

Command boundaries and loop controls for [bf](../SKILL.md).

## Read-Only vs Mutating Commands

- **Strictly read-only**: `status`, `events`, `logs`, `state show`, `review`, `read`, `query`, `check`, and `schema`.
- **Mutating (loops or file writes)**: `init`, `build`, `ingest`, `run` (`--group`), `pause`, `resume`, `state ack|reset|prune`, `view export`, `emit`, and `watch`. Preview with `--dry-run` and execute only with authority.

## Loop Diagnostics and Controls

```bash
# read-only loop diagnostics:
bf status --loops -f text       # optional: --group GROUP (includes backoff_until, skips)
bf review --due -f text         # list open {: due=YYYY-MM-DD} tasks (default 30d, or 'all')
bf state show <loop> -f text    # O(1) state lookup
bf logs <loop> --errors -f text

# mutating loop controls and exports (run only with authority):
bf view export <view> <dest> --dry-run   # standalone scrubbed, indexed projection
bf run <loop> --dry-run
bf run --failed
bf pause <loop> --for 2h
bf resume <loop>
bf emit <kind> --data '{"id":"..."}' --dedupe
```
