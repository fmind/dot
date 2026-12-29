# README Standard & Plain Repository Docs

Keep `README.md` scannable and plain `docs/*.md` files flat, operational, and demand-driven past ~250 lines.

## Ownership Boundaries

| Surface     | Canonical owner    | Scope                                                             |
| ----------- | ------------------ | ----------------------------------------------------------------- |
| `README.md` | Front door         | Value pitch, overview diagram, verified quickstart, links         |
| `AGENTS.md` | Agent constitution | Repo invariants, safe local commands, top-level router            |
| `claims/`   | Executable spec    | Public behavioral guarantees, refusals, `CONTEXT.md` non-goals    |
| `docs/*.md` | Operational guides | Install, configuration, architecture, Day-2 operations, decisions |

Link to `claims/`, `--help`, `pkg.go.dev`, or `mise.toml` instead of duplicating flags, contracts, or tasks.

## README Standard

Answer **Is this for me? What will I get? How do I use it?** using the [README starter](templates/README.md) with no manual ToC.

1. **Banner SVG**: Centered `v01-framed-card` SVG (`logo`, name, tagline, outlined `Google Sans`, transparent outside `#174EA6`).
   - Save it at `docs/assets/banner.svg` (or `.github/assets/banner.svg` in chezmoi repos).
1. **`# Title` and badges**: Project name plus 3 to 5 evidence-backed badges (table below).
1. **Description**: 1 to 3 short plain sentences, one per paragraph.
1. **Overview diagram**: One compact inline `flowchart LR` (or `mindmap` if dark-mode verified) with zero hardcoded colors per [mermaid](../../../diagrams-as-code/references/mermaid.md).
1. **`## Features`**: 3 to 5 bold-led single-line bullets of concrete outcomes.
1. **`## Prerequisites` (optional)**: Omit for static single binaries, or use a short table.
1. **`## Install`**: Copyable install command and smoke check.
1. **`## Usage`**: Real commands linking `--help`, `pkg.go.dev`, `claims/`, or `docs/*.md`.
1. **`## Development`**: Key `mise` tasks in a short table.
1. **`## Security`**: Link `https://github.com/<owner>/<repo>/security/policy` on public repos (omit on private repos without `SECURITY.md`).
1. **`## License`**: Link `[MIT](LICENSE)` (or the repo license) with copyright line.

Skip hype, `"Try it in 30 seconds"`, and `foo/bar` examples. Separate sentences with blank lines (`dprint` merges adjacent lines) and keep lines around ~120 chars.

### Badges by Repo Type

| Repo type                        | Recommended badges (3 to 5 max)                  | Notes                                             |
| :------------------------------- | :----------------------------------------------- | :------------------------------------------------ |
| **Private / Lean**               | None, or `CI` if Actions runs                    | Skip third-party shields.io badges                |
| **Go library or CLI + library**  | `CI`, `Go Reference`, `Release`, `Go`, `License` | Drop `Go Reference` without public API            |
| **Python package**               | `CI`, `PyPI`, `Python`, `License` (opt. `Docs`)  | Add `PyPI`/`Python` only after publish            |
| **Dotfiles / standalone binary** | `CI`, `Release`, `License`                       | Skip runtime badges listed in prerequisites       |
| **Web app / service**            | `CI`, `Release` (if tagged), `License` (public)  | Derive compatibility badges from checked metadata |

## Flat Starter Set (`docs/*.md`)

Add only files the repo earns, linking siblings with relative `.md` paths and avoiding Zensical-only syntax:

- **`docs/install.md`**: Prerequisites, platform setup, and auth past `README.md`.
- **`docs/configuration.md`**: Config files, env vars, defaults, and secret boundaries.
- **`docs/architecture.md`**: 1 to 2 page stable map using [architecture starter](templates/architecture.md) (no line numbers or volatile symbols).
- Graduate multi-diagram views here while keeping `README.md` to one overview.
- **`docs/operations.md`**: Day-2 upgrades, backups, and troubleshooting, graduating to `docs/runbooks/<service>.md` for multi-service ops.
- **`docs/decisions/NNNN-<slug>.md`**: Immutable ADRs per [adr-rfc](../adr-rfc.md).

## Diagram Hygiene

Follow [mermaid](../../../diagrams-as-code/references/mermaid.md) for theme-safe diagram types and size limits (~10 to 12 semantic nodes per question, no flags/schemas/claim IDs inside boxes).

Use numbered steps instead of diagrams for linear install or config procedures, and validate every changed block via `mermaid render --format svg --warnings`.
