---
name: fmind
description: "Query Médéric Hurier's public portfolio, articles, and daily tech news via fmind."
---

# Public Portfolio & News (`fmind`)

Live read-only client for Médéric Hurier's public site ([fmind.dev](https://www.fmind.dev/)), installed globally via [fmind/cli](https://github.com/fmind/cli) (`--profile-url <url>` or `FMIND_PROFILE_URL` overrides origin).

Use [bf](../SKILL.md) for private brain data (projects, tasks, decisions, mail, calendar, Git).

## Commands

| Surface                  | Commands                                                                                                                    | Notes                                                                                                                   |
| ------------------------ | --------------------------------------------------------------------------------------------------------------------------- | ----------------------------------------------------------------------------------------------------------------------- |
| Profile and track record | `whoami`, `profile`, `about`, `skills`, `experiences`, `certifications`, `community`, `papers`, `projects`, `sites`, `hire` | Pass `--json`. `profile` exports the full validated document                                                            |
| Articles                 | `tags`, `articles [query...] [--tag <tag>] [--limit <N>]`, `read <slug>`                                                    | `articles` shows 6 recent (10 when filtering). `tags --json` adds `article_count`. `--json` overrides `--raw` on `read` |
| News                     | `news [query...] [--category <cat>] [--medium <med>] [--limit <N>]`, `news read <slug> [--raw]`                             | Defaults to `1` edition without terms or filters and `10` when filtering                                                |
| MCP bridge               | `fmind mcp`                                                                                                                 | Serves remote MCP tools, resources, and prompts over stdio (rejects `--json`)                                           |
| Shell completions        | `fmind completion <bash\|zsh\|fish\|pwsh>`                                                                                  | Prints shell completion script for Bash, Zsh, Fish, or PowerShell                                                       |

```bash
fmind --json whoami
fmind --json profile
fmind --json articles "agents" --limit 5
fmind --json articles --tag Agent --limit 5
fmind read <slug> --raw
fmind --json news --category <cat> --limit 3
fmind news read <slug> --raw
```

## Boundaries

- **Output format**: Pass `--json` for top-level JSON objects (and stderr JSON error envelopes), `--color=auto|always|never` or `--no-color`, and `--timeout <d>`.
- **External copy**: Apply [humanize](../../humanize/SKILL.md) when drafting external-facing copy from verified tool output.
